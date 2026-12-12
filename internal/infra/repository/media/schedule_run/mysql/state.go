package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type scheduleSnapshot struct {
	dvrID    uint64
	cameraID uint64
	userID   uint64
	start    string
	end      string
	days     []uint32
	enabled  bool
	status   string
	cursor   time.Time
	version  string
}

func (s scheduleSnapshot) current(start time.Time) bool {
	return s.enabled && s.status == "active" && s.cursor.Equal(start)
}

func (s scheduleSnapshot) windowEnd(scheduledStart time.Time) (time.Time, error) {
	start, err := time.Parse("15:04:05", s.start)
	if err != nil {
		return time.Time{}, err
	}
	end, err := time.Parse("15:04:05", s.end)
	if err != nil {
		return time.Time{}, err
	}
	day := scheduledStart.UTC()
	out := time.Date(day.Year(), day.Month(), day.Day(), end.Hour(), end.Minute(), end.Second(), 0, time.UTC)
	if !end.After(start) {
		out = out.AddDate(0, 0, 1)
	}
	return out, nil
}

type scheduleRun struct {
	version        string
	owner          string
	leaseExpiresAt time.Time
	recordingID    uint64
	outcome        portsmedia.ScheduleRunOutcome
	reason         string
}

type capture struct {
	id       uint64
	path     string
	status   string
	dvrID    uint64
	cameraID uint64
	end      time.Time
}

func (c capture) outcome() portsmedia.ScheduleRunOutcome {
	switch c.status {
	case "processing", "completed":
		return portsmedia.ScheduleRunStarted
	case "failed":
		return portsmedia.ScheduleRunSkipped
	default:
		return ""
	}
}

func (c capture) matches(schedule scheduleSnapshot, end time.Time) bool {
	return c.dvrID == schedule.dvrID && c.cameraID == schedule.cameraID && c.end.Equal(end) && c.path != ""
}

func lockSchedule(ctx context.Context, tx *mysqldb.Tx, id uint64) (scheduleSnapshot, error) {
	var out scheduleSnapshot
	var cursor, updatedAt sql.NullTime
	var days []byte
	err := tx.QueryRowContext(ctx, `
SELECT dvr_id, camera_id, COALESCE(user_id, 0), COALESCE(enabled, FALSE),
       COALESCE(start_time, '00:00:00'), COALESCE(end_time, '23:59:59'),
       COALESCE(days_of_week, JSON_ARRAY()), COALESCE(status, 'inactive'),
       next_run_time, updated_at
FROM recording_schedules WHERE id = ? FOR UPDATE
`, id).Scan(&out.dvrID, &out.cameraID, &out.userID, &out.enabled, &out.start, &out.end,
		&days, &out.status, &cursor, &updatedAt)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(days, &out.days); err != nil {
		return out, fmt.Errorf("decode schedule weekdays: %w", err)
	}
	out.cursor = cursor.Time.UTC()
	// MySQL stores updated_at at second precision. Include the execution fields
	// so changing a schedule and its window within the same second is fenced.
	checksum := sha256.Sum256([]byte(fmt.Sprintf("%d|%d|%d|%t|%q|%q|%s|%q|%s",
		out.dvrID, out.cameraID, out.userID, out.enabled, out.start, out.end, days,
		out.status, updatedAt.Time.UTC().Format(time.RFC3339Nano))))
	out.version = hex.EncodeToString(checksum[:])
	return out, nil
}

func lockRun(ctx context.Context, tx *mysqldb.Tx, ref portsmedia.ScheduleRunRef) (scheduleRun, error) {
	var run scheduleRun
	var expires sql.NullTime
	err := tx.QueryRowContext(ctx, `
SELECT schedule_version, COALESCE(owner_token, ''), lease_expires_at,
       COALESCE(recording_id, 0), COALESCE(outcome, ''), COALESCE(outcome_reason, '')
FROM recording_schedule_runs WHERE schedule_id = ? AND scheduled_start = ? FOR UPDATE
`, ref.ScheduleID, ref.ScheduledStart).Scan(&run.version, &run.owner, &expires, &run.recordingID, &run.outcome, &run.reason)
	run.leaseExpiresAt = expires.Time.UTC()
	return run, err
}

func lockOwnedRun(ctx context.Context, tx *mysqldb.Tx, ref portsmedia.ScheduleRunRef) (scheduleSnapshot, scheduleRun, error) {
	schedule, err := lockSchedule(ctx, tx, ref.ScheduleID)
	if errors.Is(err, sql.ErrNoRows) {
		return scheduleSnapshot{}, scheduleRun{}, portsmedia.ErrScheduleRunOwnership
	}
	if err != nil {
		return scheduleSnapshot{}, scheduleRun{}, err
	}
	if !schedule.current(ref.ScheduledStart) {
		return scheduleSnapshot{}, scheduleRun{}, portsmedia.ErrScheduleRunOwnership
	}
	run, err := lockRun(ctx, tx, ref)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (run.owner != ref.AttemptToken || run.version != schedule.version)) {
		return scheduleSnapshot{}, scheduleRun{}, portsmedia.ErrScheduleRunOwnership
	}
	return schedule, run, err
}

func databaseTime(ctx context.Context, tx *mysqldb.Tx) (time.Time, error) {
	var now time.Time
	err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now)
	return now.UTC(), err
}

func readRecording(ctx context.Context, tx *mysqldb.Tx, scheduleID, id uint64) (capture, error) {
	var out capture
	if id == 0 {
		return out, nil
	}
	err := tx.QueryRowContext(ctx, `
SELECT id, file_path, status, dvr_id, camera_id, end_time
FROM recordings WHERE id = ? AND schedule_id = ? FOR UPDATE
`, id, scheduleID).Scan(&out.id, &out.path, &out.status, &out.dvrID, &out.cameraID, &out.end)
	if errors.Is(err, sql.ErrNoRows) {
		return capture{}, nil
	}
	return out, err
}

func loadLegacyRun(ctx context.Context, tx *mysqldb.Tx, ref portsmedia.ScheduleRunRef, end time.Time, schedule scheduleSnapshot) (scheduleRun, error) {
	key := fmt.Sprintf("schedule:%d:%s", ref.ScheduleID, ref.ScheduledStart.UTC().Format(time.RFC3339))
	var status string
	var raw []byte
	err := tx.QueryRowContext(ctx, `
SELECT status, response_json FROM idempotency_keys
WHERE scope = 'scheduler.start_record' AND idempotency_key = ?
`, key).Scan(&status, &raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return scheduleRun{}, err
	}

	if status == "completed" {
		var response struct {
			Status      string `json:"status"`
			RecordingID uint64 `json:"recording_id"`
		}
		if err := json.Unmarshal(raw, &response); err == nil && response.Status == "started" {
			run := scheduleRun{outcome: portsmedia.ScheduleRunStarted, reason: "legacy_started"}
			candidate, err := readRecording(ctx, tx, ref.ScheduleID, response.RecordingID)
			if err != nil {
				return scheduleRun{}, err
			}
			if candidate.matches(schedule, end) {
				run.recordingID = candidate.id
			}
			return run, nil
		}
		// A completed key is terminal even if an older response cannot be decoded.
		return scheduleRun{outcome: portsmedia.ScheduleRunSkipped, reason: "legacy_completed"}, nil
	}

	rows, err := tx.QueryContext(ctx, `
SELECT id, file_path, status, dvr_id, camera_id, end_time FROM recordings
WHERE schedule_id = ? AND recording_type = 'scheduled' AND root_recording_id = id
  AND start_time >= ? AND start_time < ? AND end_time = ?
ORDER BY id LIMIT 2 FOR UPDATE
`, ref.ScheduleID, ref.ScheduledStart, end, end)
	if err != nil {
		return scheduleRun{}, err
	}
	defer rows.Close()

	var candidates []capture
	for rows.Next() {
		var item capture
		if err := rows.Scan(&item.id, &item.path, &item.status, &item.dvrID, &item.cameraID, &item.end); err != nil {
			return scheduleRun{}, err
		}
		candidates = append(candidates, item)
	}
	if err := rows.Err(); err != nil {
		return scheduleRun{}, err
	}
	if len(candidates) == 0 {
		// The old TTL has no ownership meaning after the old schedulers drain.
		return scheduleRun{}, nil
	}
	if len(candidates) > 1 || !candidates[0].matches(schedule, end) {
		return scheduleRun{outcome: portsmedia.ScheduleRunSkipped, reason: "legacy_recording_ambiguous"}, nil
	}
	recording := candidates[0]
	return scheduleRun{recordingID: recording.id, outcome: recording.outcome(), reason: "legacy_recording"}, nil
}

func nullableID(id uint64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func outcomeTime(outcome portsmedia.ScheduleRunOutcome, now time.Time) any {
	if outcome == "" {
		return nil
	}
	return now
}
