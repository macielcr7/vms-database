package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func persistCoverageRecoveryReason(ctx context.Context, tx *mysqldb.Tx, periodID uint64, reason string) error {
	var scheduleID uint64
	var scheduledStart time.Time
	err := tx.QueryRowContext(ctx, `
SELECT s.schedule_id,s.scheduled_start
FROM recording_schedule_runs s
JOIN period_recordings p ON p.auto_schedule_id=s.schedule_id AND p.auto_scheduled_start=s.scheduled_start
WHERE p.id=? AND p.auto_schedule_id IS NOT NULL
  AND p.camera_id=s.coverage_camera_id AND p.dvr_id=s.coverage_dvr_id
  AND s.coverage_check_at IS NOT NULL
FOR UPDATE OF s SKIP LOCKED`, periodID).Scan(&scheduleID, &scheduledStart)
	if errors.Is(err, sql.ErrNoRows) {
		// The coverage reconciler owns the occurrence. It will observe this
		// period after commit and update the current reason on its next pass.
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE recording_schedule_runs
SET recovery_reason=?,recovery_checked_at=UTC_TIMESTAMP(6)
WHERE schedule_id=? AND scheduled_start=? AND coverage_check_at IS NOT NULL`, reason, scheduleID, scheduledStart)
	return err
}

func persistStorageRecoveryReason(ctx context.Context, tx *mysqldb.Tx, periodID uint64) error {
	return persistCoverageRecoveryReason(ctx, tx, periodID, domain.CoverageRecoveryStorageUnavailable)
}
