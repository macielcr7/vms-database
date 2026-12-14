package mysql

import (
	"context"
	"database/sql"
	"errors"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// Only the Engine's explicit admission rejection precedes all SDK work.
// Both records are locked by FinishPeriodRun. Never allocate a second replay
// or restore dispatch proof for a timeout, lost response or stale worker.
func deferCapacity(ctx context.Context, tx *mysqldb.Tx, id, replay uint64) (bool, error) {
	var retries uint32
	err := tx.QueryRowContext(ctx, `SELECT auto_capacity_retries FROM period_recordings
 WHERE id=? AND auto_schedule_id IS NOT NULL AND status_message='engine_attempt_uncertain: dispatching'`, id).Scan(&retries)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var res sql.Result
	if retries < 3 {
		res, err = tx.ExecContext(ctx, `UPDATE replay_sessions SET period_run_unstarted_for_id=?
 WHERE id=? AND capture_generation=0 AND period_run_unstarted_for_id IS NULL`, id, replay)
	} else {
		res, err = tx.ExecContext(ctx, `UPDATE replay_sessions SET status='failed',conversion_status='skipped',conversion_error='replay_capacity_reached'
 WHERE id=? AND capture_generation=0 AND period_run_unstarted_for_id IS NULL`, replay)
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return false, err
	}
	res, err = tx.ExecContext(ctx, `UPDATE period_recordings
 SET status=IF(auto_capacity_retries<3,'pending','failed'),status_message='replay_capacity_reached',
     release_at=IF(auto_capacity_retries<3,TIMESTAMPADD(SECOND,?,UTC_TIMESTAMP()),release_at),
     run_owner_token=NULL,run_lease_expires_at=NULL,auto_capacity_retries=LEAST(auto_capacity_retries+1,3)
 WHERE id=? AND run_lease_expires_at>UTC_TIMESTAMP(6)`, 60<<min(retries, 3), id)
	if err != nil {
		return false, err
	}
	n, err = res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n != 1 {
		return false, errLeaseExpired
	}
	return true, nil
}
