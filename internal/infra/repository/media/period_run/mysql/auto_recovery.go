package mysql

import (
	"context"
	"database/sql"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const (
	recoveryOriginChanged      = "automatic_recovery_origin_changed"
	recoveryStorageUnavailable = "automatic_recovery_storage_unavailable"
)

// Revalidate the immutable origin before linking a replay and again after
// the scheduler fetched camera details, immediately before engine dispatch.
// Manual requests have no automatic origin and keep their previous semantics.
func recoveryAuthorization(ctx context.Context, tx *mysqldb.Tx, id uint64, checkStorage bool) (*uint32, string, error) {
	var dvrID uint64
	var manual bool
	var channel sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT p.auto_schedule_id IS NULL, (
 SELECT s.coverage_channel FROM recording_schedule_runs s
 JOIN cameras c ON c.id=s.coverage_camera_id AND c.channel=s.coverage_channel
 JOIN dvrs d ON d.id=s.coverage_dvr_id AND d.id=c.dvr_id AND d.condominium_id <=> s.coverage_condominium_id
 JOIN system_alerts a ON a.id=s.coverage_alert_id AND a.source='vms-scheduler'
   AND a.alert_type='RECORDING_COVERAGE_GAP' AND a.resolved=0
   AND a.resource_type='camera' AND a.resource_id=c.id
 JOIN recording_recovery_slots slot ON slot.period_id=p.id
 WHERE s.schedule_id=p.auto_schedule_id AND s.scheduled_start=p.auto_scheduled_start
   AND s.coverage_check_at IS NOT NULL AND s.scheduled_end>=UTC_TIMESTAMP()-INTERVAL 24 HOUR
   AND p.start_time>=s.scheduled_start AND p.end_time<=s.scheduled_end
   AND c.id=p.camera_id AND d.id=p.dvr_id AND c.status='active' AND c.recording_enabled AND d.status='active'
) AS channel, p.dvr_id FROM period_recordings p WHERE p.id=?`, id).Scan(&manual, &channel, &dvrID)
	if err != nil || manual {
		return nil, "", err
	}
	if !channel.Valid {
		return nil, recoveryOriginChanged, nil
	}
	if checkStorage {
		blocked, err := mysqldb.RecoveryStorageBlocked(ctx, tx, dvrID)
		if err != nil {
			return nil, "", err
		}
		if blocked {
			return nil, recoveryStorageUnavailable, nil
		}
	}
	v := uint32(channel.Int64)
	return &v, "", nil
}
