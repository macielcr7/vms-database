package mysql

import (
	"context"
	"database/sql"
	"errors"

	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// guardDvrUpdate serializes edits with a transfer and rechecks the scope used
// to authorize the request. Only a real membership change pays for the checks
// against cameras, leases, alerts and media.
func guardDvrUpdate(ctx context.Context, tx *mysqldb.Tx, id uint64, p portscatalog.DvrUpdatePatch) error {
	var current uint64
	err := tx.QueryRowContext(ctx, "SELECT COALESCE(condominium_id,0) FROM dvrs WHERE id=? FOR UPDATE", id).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && p.ExpectedCondominiumID != nil && current != *p.ExpectedCondominiumID) {
		return portscommon.ErrNotFound
	}
	if err != nil {
		return err
	}
	if p.CondominiumID != nil && (*p.CondominiumID == 0 || p.ClearCondominium) {
		return portscatalog.ErrCondominiumUnavailable
	}
	if !p.ClearCondominium && (p.CondominiumID == nil || *p.CondominiumID == current) {
		return nil
	}
	if err := authorizeTransfer(ctx, tx, p.TransferUserID, p.TransferRoleID); err != nil {
		return err
	}
	if current == 0 && p.ClearCondominium {
		return nil
	}
	if p.CondominiumID != nil {
		var target uint64
		err := tx.QueryRowContext(ctx, "SELECT id FROM condominiums WHERE id=? AND status='active' FOR SHARE", *p.CondominiumID).Scan(&target)
		if errors.Is(err, sql.ErrNoRows) {
			return portscatalog.ErrCondominiumUnavailable
		}
		if err != nil {
			return err
		}
	}
	// Hold all camera rows before checking their children. A concurrent live,
	// recording or reception transaction must complete before the scope changes.
	rows, err := tx.QueryContext(ctx, "SELECT id, continuous_stream_enabled FROM cameras WHERE dvr_id=? ORDER BY id FOR UPDATE", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cameraID uint64
		var continuous bool
		if err := rows.Scan(&cameraID, &continuous); err != nil {
			return err
		}
		if continuous {
			return portscatalog.ErrDvrInUse
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var inUse bool
	if err := tx.QueryRowContext(ctx, dvrDependencies, id).Scan(&inUse); err != nil {
		return err
	}
	if inUse {
		return portscatalog.ErrDvrInUse
	}
	return nil
}

// Follow the same global administrator policy as the Gateway. The current
// account and grants are checked under lock instead of trusting a role number.
func authorizeTransfer(ctx context.Context, tx *mysqldb.Tx, userID, roleID uint64) error {
	if userID == 0 || roleID == 0 {
		return portscommon.ErrForbidden
	}
	var actor uint64
	err := tx.QueryRowContext(ctx, `
SELECT u.id FROM users u
JOIN roles r ON r.id=u.role_id AND r.status='active'
JOIN role_permissions wr ON wr.role_id=r.id
JOIN permissions w ON w.id=wr.permission_id AND w.status='active' AND w.permission='dvrs.write'
JOIN role_permissions ar ON ar.role_id=r.id
JOIN permissions a ON a.id=ar.permission_id AND a.status='active'
 AND a.permission IN ('access_control.read','access_control.write','access_control.delete')
WHERE u.id=? AND u.role_id=? AND u.status='active' AND u.condominium_id IS NULL
LIMIT 1 FOR SHARE`, userID, roleID).Scan(&actor)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrForbidden
	}
	return err
}

// Check both endpoints. Evidence can outlive a camera and a camera can have
// been reassigned within the same condominium. Never move a retained history
// to another scope. Inventory rows alone are not a usage signal.
const dvrDependencies = `
SELECT
 EXISTS (SELECT 1 FROM dvr_engine_leases WHERE dvr_id=d.id AND lease_expires_at>UTC_TIMESTAMP(6) FOR SHARE)
 OR EXISTS (SELECT 1 FROM live_stream_sessions WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM recording_schedules WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM recordings WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM replay_sessions WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM period_recordings WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM live_wall_layouts WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM camera_groups WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM media_snapshots WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM media_clips WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM media_exports WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM dvr_storage_health WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM system_storage_alert_state WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM storage_incidents WHERE dvr_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM recording_policy_bindings WHERE scope_kind='dvr' AND scope_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM recording_recovery_policies WHERE scope='dvr' AND target_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM system_alerts WHERE resource_type='dvr' AND resource_id=d.id FOR SHARE)
 OR EXISTS (SELECT 1 FROM system_device_health_snapshots WHERE resource_type='dvr' AND resource_id=d.id
             AND (last_signal_at IS NOT NULL OR last_video_report_at IS NOT NULL) FOR SHARE)
 OR EXISTS (
  SELECT 1 FROM cameras c WHERE c.dvr_id=d.id AND (
   EXISTS (SELECT 1 FROM live_stream_sessions WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM recording_schedules WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM recordings WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM replay_sessions WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM period_recordings WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM media_snapshots WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM media_clips WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM media_exports WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM dvr_storage_channels WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_storage_alert_state WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_camera_video_quality_hours WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_camera_video_alert_state WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_camera_video_reception_hours WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_camera_video_reception_sessions WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_camera_video_reception_alert_state WHERE camera_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM recording_policy_bindings WHERE scope_kind='camera' AND scope_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM recording_recovery_policies WHERE scope='camera' AND target_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_alerts WHERE resource_type='camera' AND resource_id=c.id FOR SHARE)
   OR EXISTS (SELECT 1 FROM system_device_health_snapshots WHERE resource_type='camera' AND resource_id=c.id
               AND (last_signal_at IS NOT NULL OR last_video_report_at IS NOT NULL) FOR SHARE)
  ) FOR SHARE
 )
FROM dvrs d WHERE d.id=? FOR SHARE`
