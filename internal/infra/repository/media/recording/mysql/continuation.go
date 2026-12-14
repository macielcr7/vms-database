package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// ReserveContinuation installs the successor and its start lease in one transaction.
// A later claimant always reuses the successor's ID and path.
func (r *Repository) ReserveContinuation(ctx context.Context, recordingID uint64, minSeconds uint32) (portsmedia.RecordingContinuation, error) {
	var out portsmedia.RecordingContinuation
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var p portsmedia.RecordingCreateParams
		var userID, scheduleID, retentionDays, replacementID, rootID sql.NullInt64
		var status, message string
		var retentionAttempt uint64
		err := tx.QueryRowContext(ctx, `
SELECT dvr_id, camera_id, user_id, schedule_id, retention_days, recording_type, end_time,
       status, COALESCE(status_message, ''), replacement_recording_id, root_recording_id, retention_attempt
FROM recordings WHERE id = ? FOR UPDATE
`, recordingID).Scan(&p.DvrID, &p.CameraID, &userID, &scheduleID, &retentionDays, &p.RecordingType, &p.EndTime,
			&status, &message, &replacementID, &rootID, &retentionAttempt)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == "completed" {
			out.Message = "already_completed"
			return nil
		}
		if retentionAttempt != 0 || status != "failed" ||
			(!strings.HasPrefix(message, "recording_aborted_after_dvr_lease_loss") &&
				message != "recording_aborted_during_engine_shutdown" &&
				message != "capture_interrupted_by_engine_restart" &&
				message != "recording_continuation_start_unconfirmed") {
			out.Message = "not_recoverable"
			return nil
		}

		successorID := uint64(replacementID.Int64)
		var startLease sql.NullTime
		var generation uint64
		if successorID != 0 {
			if err := tx.QueryRowContext(ctx, `
SELECT status, continuation_generation, continuation_start_lease_expires_at, retention_attempt
FROM recordings WHERE id = ? FOR UPDATE
`, successorID).Scan(&status, &generation, &startLease, &retentionAttempt); err != nil {
				return err
			}
			if status != "pending" || generation == 0 || retentionAttempt != 0 {
				out.Message = "already_recovered"
				out.Recording, err = getRecording(ctx, tx, successorID)
				return err
			}
		}

		var now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
			return err
		}
		remaining := p.EndTime.Sub(now)
		if remaining <= 0 {
			out.Message = "window_expired"
			return nil
		}
		seconds := uint32((remaining + time.Second - 1) / time.Second)
		if seconds < minSeconds {
			out.Message = "remaining_window_too_short"
			return nil
		}
		if startLease.Valid && startLease.Time.After(now) {
			out.Message = "continuation_in_progress"
			out.Recording, err = getRecording(ctx, tx, successorID)
			return err
		}
		root := uint64(rootID.Int64)
		if root == 0 {
			root = recordingID
		}
		if successorID == 0 {
			p.UserID = uint64(userID.Int64)
			p.ScheduleID = uint64(scheduleID.Int64)
			p.RetentionDays = uint32(retentionDays.Int64)
			p.StartTime = now.UTC().Truncate(time.Second)
			p.DurationSeconds = seconds
			successorID, _, err = CreateInTx(ctx, tx, p)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE recordings SET replacement_recording_id = ? WHERE id = ?`, successorID, recordingID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE recordings
SET root_recording_id = ?,
    continuation_generation = continuation_generation + 1,
    continuation_start_lease_expires_at = UTC_TIMESTAMP(6) + INTERVAL 30 SECOND,
    continuation_start_token = NULL
WHERE id = ?
`, root, successorID); err != nil {
			return err
		}
		out.Claimed = true
		out.RemainingSeconds = seconds
		out.Recording, err = getRecording(ctx, tx, successorID)
		return err
	})
	if err != nil {
		return portsmedia.RecordingContinuation{}, err
	}
	return out, nil
}

// UpdateContinuation commits a write-ahead start or settles that Engine's capture.
func (r *Repository) UpdateContinuation(ctx context.Context, recordingID uint64, p portsmedia.RecordingContinuationUpdate) (portsmedia.RecordingContinuationResult, error) {
	var out portsmedia.RecordingContinuationResult
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var current, startToken string
		var generation, retentionAttempt uint64
		var lease sql.NullTime
		var end time.Time
		err := tx.QueryRowContext(ctx, `
SELECT status, continuation_generation, COALESCE(continuation_start_token, ''),
       continuation_start_lease_expires_at, retention_attempt, end_time
FROM recordings WHERE id = ? FOR UPDATE
`, recordingID).Scan(&current, &generation, &startToken, &lease, &retentionAttempt, &end)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrNotFound
		}
		if err != nil {
			return err
		}
		if generation == 0 || generation != p.Generation || retentionAttempt != 0 {
			return nil
		}
		if current == p.Status && startToken == p.StartToken {
			out.Accepted = true
			return nil
		}
		if p.Status == "processing" {
			if current != "pending" || !lease.Valid {
				return nil
			}
			var now time.Time
			if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
				return err
			}
			if !lease.Time.After(now) || !end.After(now) {
				return nil
			}
			_, err = tx.ExecContext(ctx, `
UPDATE recordings
SET status = 'processing', continuation_start_token = ?, continuation_start_lease_expires_at = NULL
WHERE id = ?
`, p.StartToken, recordingID)
		} else {
			if current != "processing" || startToken != p.StartToken {
				return nil
			}
			_, err = tx.ExecContext(ctx, `
UPDATE recordings
SET status = ?, status_message = NULLIF(?, ''),
    source_frame_rate = CASE WHEN ? = 'completed' AND ? <> '' THEN ? ELSE source_frame_rate END,
    captured_duration_ms = CASE WHEN ? = 'completed' THEN COALESCE(captured_duration_ms, ?) ELSE captured_duration_ms END
WHERE id = ?
`, p.Status, p.Message, p.Status, p.SourceFrameRate, p.SourceFrameRate, p.Status, p.CapturedDurationMS, recordingID)
		}
		if err != nil {
			return err
		}
		out = portsmedia.RecordingContinuationResult{Accepted: true, Changed: true}
		return nil
	})
	if err != nil {
		return portsmedia.RecordingContinuationResult{}, err
	}
	return out, nil
}
