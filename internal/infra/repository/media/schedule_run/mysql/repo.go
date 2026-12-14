// Package mysql persists the ownership and outcome of scheduled recording runs.
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	recordingmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/recording/mysql"
)

const attemptLease = 45 * time.Second

var errWindowElapsed = errors.New("schedule window elapsed during recording preparation")

// Repository stores the cursor and occurrence under the same transaction.
type Repository struct {
	db *mysqldb.DB
}

// New binds the schedule run repository to the database.
func New(db *mysqldb.DB) *Repository {
	return &Repository{db: db.WithRepository("media_schedule_run")}
}

// Claim takes ownership using the database clock and the observed schedule cursor.
func (r *Repository) Claim(ctx context.Context, ref portsmedia.ScheduleRunRef) (portsmedia.ScheduleRunClaim, error) {
	out := portsmedia.ScheduleRunClaim{Status: portsmedia.ScheduleRunStale}
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		schedule, err := lockSchedule(ctx, tx, ref.ScheduleID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !schedule.current(ref.ScheduledStart) {
			return nil
		}
		end, err := schedule.windowEnd(ref.ScheduledStart)
		if err != nil {
			return err
		}
		run, err := lockRun(ctx, tx, ref)
		isNew := errors.Is(err, sql.ErrNoRows)
		if isNew {
			run, err = loadLegacyRun(ctx, tx, ref, end, schedule)
		}
		if err != nil {
			return err
		}
		if run.outcome == "" && run.recordingID != 0 && !isNew {
			recording, err := readRecording(ctx, tx, ref.ScheduleID, run.recordingID)
			if err != nil {
				return err
			}
			if recording.matches(schedule, end) {
				run.outcome = recording.outcome()
			}
		}
		now, err := databaseTime(ctx, tx)
		if err != nil {
			return err
		}
		if now.Before(ref.ScheduledStart) {
			return nil
		}
		if run.leaseExpiresAt.After(now) && (run.owner != ref.AttemptToken || run.version != schedule.version) {
			out.Status = portsmedia.ScheduleRunBusy
			return nil
		}
		if !isNew && run.owner == ref.AttemptToken && !run.leaseExpiresAt.After(now) {
			return nil
		}

		expires := now.Add(attemptLease)
		if isNew {
			_, err = tx.ExecContext(ctx, `
INSERT INTO recording_schedule_runs (
    schedule_id, scheduled_start, schedule_version, owner_token, lease_expires_at,
    recording_id, outcome, outcome_reason, finished_at,
    scheduled_end, coverage_camera_id, coverage_dvr_id, coverage_condominium_id, coverage_channel, coverage_check_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, (SELECT condominium_id FROM dvrs WHERE id=?),
    (SELECT channel FROM cameras WHERE id=? AND dvr_id=?), ?)
`, ref.ScheduleID, ref.ScheduledStart, schedule.version, ref.AttemptToken, expires,
				nullableID(run.recordingID), nullableString(string(run.outcome)), nullableString(run.reason),
				outcomeTime(run.outcome, now), end, schedule.cameraID, schedule.dvrID, schedule.dvrID, schedule.cameraID, schedule.dvrID, end)
		} else {
			_, err = tx.ExecContext(ctx, `
UPDATE recording_schedule_runs
SET schedule_version = ?, owner_token = ?, lease_expires_at = ?
WHERE schedule_id = ? AND scheduled_start = ?
`, schedule.version, ref.AttemptToken, expires, ref.ScheduleID, ref.ScheduledStart)
		}
		if err != nil {
			return err
		}
		out = portsmedia.ScheduleRunClaim{
			Status:         portsmedia.ScheduleRunAcquired,
			DatabaseTime:   now,
			LeaseExpiresAt: expires,
			ScheduledEnd:   end,
			DvrID:          schedule.dvrID,
			CameraID:       schedule.cameraID,
			StartTime:      schedule.start,
			EndTime:        schedule.end,
			DaysOfWeek:     schedule.days,
			Outcome:        run.outcome,
		}
		return nil
	})
	return out, err
}

// Prepare renews the claim and durably binds the recording before external capture starts.
func (r *Repository) Prepare(ctx context.Context, ref portsmedia.ScheduleRunRef, retentionDays uint32) (portsmedia.PreparedScheduleRecording, error) {
	var out portsmedia.PreparedScheduleRecording
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		schedule, run, err := lockOwnedRun(ctx, tx, ref)
		if err != nil {
			return err
		}
		now, err := databaseTime(ctx, tx)
		if err != nil {
			return err
		}
		if !run.leaseExpiresAt.After(now) {
			return portsmedia.ErrScheduleRunOwnership
		}
		out.DatabaseTime, out.LeaseExpiresAt = now, run.leaseExpiresAt
		if run.outcome != "" {
			out.Outcome = run.outcome
			return nil
		}
		end, err := schedule.windowEnd(ref.ScheduledStart)
		if err != nil {
			return err
		}
		recording, err := readRecording(ctx, tx, ref.ScheduleID, run.recordingID)
		if err != nil {
			return err
		}
		if run.recordingID != 0 {
			if recording.id == 0 || !recording.matches(schedule, end) {
				out.Outcome = portsmedia.ScheduleRunSkipped
				return nil
			}
			if outcome := recording.outcome(); outcome != "" {
				out.Outcome = outcome
				return nil
			}
		}

		duration := secondsRemaining(ref.ScheduledStart, end, now)
		if duration == 0 {
			out.Outcome = portsmedia.ScheduleRunSkipped
			return nil
		}
		if recording.id == 0 {
			recording.id, recording.path, err = recordingmysql.CreateInTx(ctx, tx, portsmedia.RecordingCreateParams{
				ScheduleID: ref.ScheduleID, DvrID: schedule.dvrID, CameraID: schedule.cameraID, UserID: schedule.userID,
				RetentionDays: retentionDays, RecordingType: "scheduled", StartTime: now,
				EndTime: end, DurationSeconds: duration,
			})
			if err != nil {
				return err
			}
		}

		// Read the clock after any wait on the recordings table as well.
		now, err = databaseTime(ctx, tx)
		if err != nil {
			return err
		}
		out.DatabaseTime = now
		duration = secondsRemaining(ref.ScheduledStart, end, now)
		if duration == 0 {
			out.Outcome = portsmedia.ScheduleRunSkipped
			return errWindowElapsed
		}
		expires := now.Add(attemptLease)
		if err := requireOwnedChange(tx.ExecContext(ctx, `
UPDATE recording_schedule_runs
SET recording_id = ?, lease_expires_at = ?
WHERE schedule_id = ? AND scheduled_start = ? AND owner_token = ?
  AND lease_expires_at > UTC_TIMESTAMP(6)
`, recording.id, expires, ref.ScheduleID, ref.ScheduledStart, ref.AttemptToken)); err != nil {
			return err
		}
		out.LeaseExpiresAt = expires
		out.RecordingID = recording.id
		out.FilePath = recording.path
		out.DurationSeconds = duration
		return nil
	})
	if errors.Is(err, errWindowElapsed) {
		return out, nil
	}
	return out, err
}

// Finish records the outcome and advances the same cursor, or rolls both back.
func (r *Repository) Finish(ctx context.Context, in portsmedia.FinishScheduleRun) error {
	return mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		_, run, err := lockOwnedRun(ctx, tx, in.Ref)
		if err != nil {
			return err
		}
		outcome, reason := in.Outcome, in.Reason
		if run.outcome != "" {
			outcome, reason = run.outcome, run.reason
		} else if outcome == portsmedia.ScheduleRunStarted && run.recordingID == 0 {
			return fmt.Errorf("%w: recording is not assigned", portsmedia.ErrScheduleRunOwnership)
		}

		if err := requireOwnedChange(tx.ExecContext(ctx, `
UPDATE recording_schedules
SET last_run_time = ?, next_run_time = ?
WHERE id = ? AND next_run_time = ?
`, in.Ref.ScheduledStart, in.NextRun, in.Ref.ScheduleID, in.Ref.ScheduledStart)); err != nil {
			return err
		}
		if outcome == portsmedia.ScheduleRunStarted && run.recordingID != 0 {
			if _, err := tx.ExecContext(ctx, `
UPDATE recordings SET status = 'processing'
WHERE id = ? AND status = 'pending'
`, run.recordingID); err != nil {
				return err
			}
		}

		// Keep the lease predicate on the last write so a wait cannot let an
		// expired attempt commit its cursor or modify the capture status.
		return requireOwnedChange(tx.ExecContext(ctx, `
UPDATE recording_schedule_runs
SET outcome = ?, outcome_reason = ?, finished_at = COALESCE(finished_at, UTC_TIMESTAMP(6)),
    owner_token = NULL, lease_expires_at = NULL
WHERE schedule_id = ? AND scheduled_start = ? AND owner_token = ?
  AND lease_expires_at > UTC_TIMESTAMP(6)
`, outcome, nullableString(reason), in.Ref.ScheduleID, in.Ref.ScheduledStart, in.Ref.AttemptToken))
	})
}

// Release makes an unfinished claim available following a definite failed attempt.
func (r *Repository) Release(ctx context.Context, ref portsmedia.ScheduleRunRef) error {
	return mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if _, _, err := lockOwnedRun(ctx, tx, ref); err != nil {
			return err
		}
		return requireOwnedChange(tx.ExecContext(ctx, `
UPDATE recording_schedule_runs
SET owner_token = NULL, lease_expires_at = NULL
WHERE schedule_id = ? AND scheduled_start = ? AND owner_token = ?
  AND lease_expires_at > UTC_TIMESTAMP(6)
`, ref.ScheduleID, ref.ScheduledStart, ref.AttemptToken))
	})
}

// InitializeCursor sets a legacy empty cursor without overwriting a concurrent edit.
func (r *Repository) InitializeCursor(ctx context.Context, scheduleID uint64, nextRun time.Time) (bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE recording_schedules SET next_run_time = ?
WHERE id = ? AND next_run_time IS NULL AND enabled = TRUE AND status = 'active'
`, nextRun, scheduleID)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func requireOwnedChange(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return portsmedia.ErrScheduleRunOwnership
	}
	return nil
}

func secondsRemaining(start, end, now time.Time) uint32 {
	if now.Before(start) || !now.Before(end) {
		return 0
	}
	return uint32(end.Sub(now) / time.Second)
}

var _ portsmedia.ScheduleRunRepository = (*Repository)(nil)
