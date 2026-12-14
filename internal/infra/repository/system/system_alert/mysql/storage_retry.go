package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type storageRetry struct{ period, replay uint64 }

// Only the exact original gap may resume. A capacity refusal restores
// positive proof, but a dispatch with an uncertain result never does.
func (run occurrence) lockStorageRetry(ctx context.Context, tx *mysqldb.Tx, start, end time.Time) (storageRetry, error) {
	var retry storageRetry
	err := tx.QueryRowContext(ctx, `
SELECT p.id, COALESCE(p.replay_session_id,0)
FROM period_recordings p LEFT JOIN replay_sessions r ON r.id=p.replay_session_id
WHERE p.auto_schedule_id=? AND p.auto_scheduled_start=? AND p.dvr_id=? AND p.camera_id=?
 AND p.start_time=? AND p.end_time=? AND p.assisted_recovery=1
 AND p.status='failed' AND p.status_message='automatic_recovery_storage_unavailable'
 AND p.auto_dispatches=p.auto_capacity_retries
 AND ((p.replay_session_id IS NULL AND p.auto_dispatches=0) OR
  (r.period_run_unstarted_for_id=p.id AND r.status='failed' AND r.conversion_status='skipped'
   AND r.conversion_error=p.status_message AND r.capture_generation=0 AND r.conversion_generation=0
   AND r.retention_attempt=0 AND r.camera_id=p.camera_id AND r.dvr_id=p.dvr_id
   AND r.start_time=p.start_time AND r.end_time=p.end_time
   AND NOT EXISTS (SELECT 1 FROM period_recordings other WHERE other.replay_session_id=r.id AND other.id<>p.id)))
LIMIT 1 FOR UPDATE SKIP LOCKED`, run.schedule, run.start, run.dvr, run.camera, start, end).Scan(&retry.period, &retry.replay)
	if errors.Is(err, sql.ErrNoRows) {
		return storageRetry{}, nil
	}
	return retry, err
}

// All normal admission checks, including policy, media, and the locked
// slot pool, must pass again. Preserve the original IDs and retry budget.
func (retry storageRetry) resume(ctx context.Context, tx *mysqldb.Tx, slot uint32) error {
	if retry.replay != 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE replay_sessions SET status='pending',
 conversion_status='pending',conversion_error=NULL WHERE id=?`, retry.replay); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE period_recordings SET status='pending',
 status_message='automatic_coverage_recovery' WHERE id=?`, retry.period); err != nil {
		return err
	}
	// A free slot can still reference this period and need not be the
	// first free slot selected in the current round.
	if _, err := tx.ExecContext(ctx, "UPDATE recording_recovery_slots SET period_id=NULL WHERE period_id=? AND slot_id<>?", retry.period, slot); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE recording_recovery_slots SET period_id=? WHERE slot_id=?", retry.period, slot)
	return err
}
