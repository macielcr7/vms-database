package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func completeRecoveryReport(ctx context.Context, tx *mysqldb.Tx, report *ports.RecoveryReport) error {
	var cameraID uint64
	if report.Scope == ports.RecoveryScopeCamera {
		cameraID = report.TargetID
	}
	mode, source, seconds, err := mysqldb.ResolveRecoveryPolicy(ctx, tx, report.CondominiumID, report.DvrID, cameraID)
	if err != nil {
		return err
	}
	report.EffectiveMode, report.EffectiveSource = mode, source
	if err := loadRecoveryRuntime(ctx, tx, report, cameraID); err != nil {
		return err
	}
	if mode == ports.RecoveryModeEnabled && report.RuntimeKnown {
		report.EffectiveMaxSeconds = report.SchedulerMaxSeconds
		if seconds > 0 {
			report.EffectiveMaxSeconds = min(seconds, report.SchedulerMaxSeconds)
		}
	}
	if report.DvrID != 0 {
		var at, lastAt sql.NullTime
		// Use the same snapshot and target as the policy. A catalog edit makes
		// the current sample stale without changing the last storage decision.
		err := tx.QueryRowContext(ctx, `
SELECT IF(d.status='active' AND h.observed_at >= d.updated_at + INTERVAL 1 SECOND, h.state, 'unknown'),
 h.observed_at,COALESCE(h.last_conclusive_state,''),h.last_conclusive_observed_at,
 COALESCE(h.last_conclusive_state IN ('missing','unavailable'),FALSE)
FROM dvrs d LEFT JOIN dvr_storage_health h ON h.dvr_id=d.id
WHERE d.id=? AND COALESCE(d.condominium_id,0)=?`, report.DvrID, report.CondominiumID).
			Scan(&report.StorageState, &at, &report.LastConclusiveState, &lastAt, &report.RecoveryBlocked)
		if err != nil {
			return err
		}
		report.StorageObservedAt, report.LastConclusiveObservedAt = at.Time, lastAt.Time
	}
	if err := fillRecoveryMetrics(ctx, tx, report); err != nil {
		return err
	}
	if !report.CapacityVisible {
		report.SchedulerLimit, report.Available = 0, 0
	}
	return nil
}

func loadRecoveryRuntime(ctx context.Context, tx *mysqldb.Tx, report *ports.RecoveryReport, cameraID uint64) error {
	var rawCameraIDs []byte
	err := tx.QueryRowContext(ctx, `
SELECT runtime.id IS NOT NULL, COALESCE(runtime.scheduler_limit,0), COALESCE(runtime.max_seconds,0),
       runtime.camera_ids,
       EXISTS(SELECT 1 FROM system_config WHERE `+"`key`"+`='media.auto_conversion_enabled' AND LOWER(TRIM(value)) IN ('true','1'))
FROM (SELECT 1 AS id) singleton
LEFT JOIN recording_recovery_runtime runtime ON runtime.id=singleton.id
    AND runtime.observed_at >= UTC_TIMESTAMP(6) - INTERVAL 180 SECOND`).
		Scan(&report.RuntimeKnown, &report.SchedulerLimit, &report.SchedulerMaxSeconds, &rawCameraIDs, &report.ConversionEnabled)
	if err != nil {
		return err
	}
	var allowlist []uint64
	if report.RuntimeKnown {
		if err := json.Unmarshal(rawCameraIDs, &allowlist); err != nil {
			return err
		}
	}
	report.Restricted = len(allowlist) > 0
	report.Allowed = cameraID == 0 || !report.Restricted || slices.Contains(allowlist, cameraID)
	return nil
}
