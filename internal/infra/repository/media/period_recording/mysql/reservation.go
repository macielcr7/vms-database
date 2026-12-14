package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	common "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// RecoveryBlocked is shared by operator and automatic recovery. Call only
// after taking the camera lock, before committing the period request.
// Automatic recovery also respects historical requests. A canceled legacy
// request can be reactivated later, and an uncertain attempt must not be retried.
func RecoveryBlocked(ctx context.Context, tx *mysqldb.Tx, camera uint64, start, end time.Time, automatic bool) (bool, error) {
	return RecoveryBlockedExcept(ctx, tx, camera, start, end, automatic, 0, 0)
}

// RecoveryBlockedExcept excludes only a locked, proven-unstarted request
// being resumed in place. Zero is never a persisted media identity.
func RecoveryBlockedExcept(ctx context.Context, tx *mysqldb.Tx, camera uint64, start, end time.Time, automatic bool, periodID, replayID uint64) (bool, error) {
	var blocked bool
	err := tx.QueryRowContext(ctx, `SELECT ? > UTC_TIMESTAMP(6) OR
EXISTS(SELECT 1 FROM recordings WHERE camera_id=? AND start_time<? AND
 (end_time>? OR (end_time IS NULL AND status IN ('pending','processing')))) OR
EXISTS(SELECT 1 FROM replay_sessions WHERE camera_id=? AND start_time<? AND id<>? AND
 (end_time>? OR (end_time IS NULL AND status IN ('pending','downloading')))) OR
EXISTS(SELECT 1 FROM period_recordings WHERE camera_id=? AND start_time<? AND end_time>? AND id<>?
 AND (? OR status IN ('pending','scheduled','processing','completed')))`,
		end, camera, end, start, camera, end, replayID, start, camera, end, start, periodID, automatic).Scan(&blocked)
	return blocked, err
}

// Protect a prior automatic reservation from a competing direct media insert.
// A manual period request already holds this camera lock when it calls CheckAutoOverlap.
func LockAndCheckAuto(ctx context.Context, tx *mysqldb.Tx, camera uint64, start, end time.Time) error {
	var id uint64
	err := tx.QueryRowContext(ctx, "SELECT id FROM cameras WHERE id=? FOR UPDATE", camera).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return common.ErrConflict
	}
	if err != nil {
		return err
	}
	return CheckAutoOverlap(ctx, tx, camera, start, end)
}

func CheckAutoOverlap(ctx context.Context, tx *mysqldb.Tx, camera uint64, start, end time.Time) error {
	var blocked bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM period_recordings
WHERE camera_id=? AND start_time<? AND end_time>? AND auto_schedule_id IS NOT NULL
 AND (status IN ('pending','scheduled','processing') OR replay_session_id IS NOT NULL))`, camera, end, start).Scan(&blocked)
	if err != nil {
		return err
	}
	if blocked {
		return common.ErrConflict
	}
	return nil
}
