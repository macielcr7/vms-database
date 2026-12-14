package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// Keep these exact SDK tokens in sync with the Gateway's loginRejected.
// A still-authenticated session can deliver video after a password change.
// Neither that video nor a later login releases an operator review.
const manualLoginHold = `(CASE WHEN a.resource_type = 'dvr' AND a.alert_type = 'DVR_OFFLINE' AND a.source = 'vms-engine'
  THEN REGEXP_LIKE(a.message, '(^|[^a-z0-9_])dvr_login_(` +
	`password_invalid|password_expired|password_change_required|user_locked|locked|blacklisted|` +
	`user_not_found|username_not_found|permission_denied|client_not_authorized)([^a-z0-9_]|$)', 'c')
  ELSE FALSE END)`

// A newly registered device may not have a scheduler snapshot yet. Seed it
// from the locked catalog rows without changing the scheduler's capture date
// or overwriting existing technical metadata on subsequent observations.
const writeDeviceSignal = `
INSERT INTO system_device_health_snapshots (
  resource_type, resource_id, name, status, snapshot_source, manufacturer, model, serial_number,
  firmware_version, dvr_id, channel, recording_enabled, streaming_enabled, continuous_stream_enabled,
  last_signal_at, last_video_report_at
)
SELECT devices.*, ?, IF(devices.kind = 'camera', ?, NULL) FROM (
  SELECT 'dvr' AS kind, id, name, status, 'catalog' AS src, manufacturer, model, serial_number,
         firmware_version, NULL AS dvr_id, NULL AS channel, NULL AS recording_enabled,
         NULL AS streaming_enabled, NULL AS continuous_stream_enabled
  FROM dvrs WHERE id = ? AND ?
  UNION ALL
  SELECT 'camera', id, name, status, 'catalog', NULL, model, NULL,
         NULL, dvr_id, channel, recording_enabled, streaming_enabled, continuous_stream_enabled
  FROM cameras WHERE id = ?
) devices
ON DUPLICATE KEY UPDATE
  last_signal_at = IF(VALUES(last_signal_at) IS NULL, last_signal_at,
      GREATEST(COALESCE(last_signal_at, VALUES(last_signal_at)), VALUES(last_signal_at))),
  last_video_report_at = VALUES(last_video_report_at),
  dvr_id = VALUES(dvr_id), channel = VALUES(channel)
`

// ReportDeviceConnectivity commits the signal, detector and alerts together.
func (r *Repository) ReportDeviceConnectivity(ctx context.Context, signal portssystem.DeviceSignal) (portssystem.DeviceAlertChanges, error) {
	var options *sql.TxOptions
	if signal.Quality != nil {
		// Catalog row locks already serialize observations. Avoid gap locks
		// between unrelated cameras when both open a new video alert.
		options = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	}
	tx, err := r.db.BeginTx(ctx, options)
	if err != nil {
		return portssystem.DeviceAlertChanges{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var changes portssystem.DeviceAlertChanges
	if err := r.reportSignalTx(ctx, tx, signal, &changes); err != nil {
		return portssystem.DeviceAlertChanges{}, err
	}
	if err := tx.Commit(); err != nil {
		return portssystem.DeviceAlertChanges{}, err
	}
	return changes, nil
}

func (r *Repository) reportSignalTx(ctx context.Context, tx *mysqldb.Tx, signal portssystem.DeviceSignal, changes *portssystem.DeviceAlertChanges) error {
	// Catalog and alert timestamps have second resolution. An edit or failure
	// in the same second cannot safely be ordered relative to this observation.
	at := signal.ObservedAt.UTC().Truncate(time.Second)
	cameraID := nullableUint64Value(signal.CameraID)
	var now time.Time
	err := tx.QueryRowContext(ctx, `
SELECT UTC_TIMESTAMP(6)
FROM dvrs d
LEFT JOIN cameras c ON c.id = ? AND c.dvr_id = d.id AND c.channel = ?
  AND c.status = 'active' AND c.updated_at < ?
WHERE d.id = ? AND d.status = 'active' AND d.updated_at < ?
  AND (? = 0 OR d.condominium_id = ?)
  AND (? IS NULL OR c.id IS NOT NULL)
FOR UPDATE`, cameraID, nullableUint32Value(signal.Channel), at, signal.DvrID, at,
		signal.CondominiumID, signal.CondominiumID, cameraID).Scan(&now)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrNotFound
	}
	if err != nil {
		return err
	}
	if signal.ObservedAt.After(now) || now.Sub(signal.ObservedAt) > 90*time.Second {
		return portscommon.ErrConflict
	}
	observed := signal.ObservedAt.UTC().Truncate(time.Millisecond)
	if signal.CameraID != nil {
		// The DVR and channel locks serialize competing reports for this camera.
		// Compare the camera-wide clock before touching either resource, including
		// reports from a previous stream profile and samples in the previous hour.
		var last sql.NullTime
		err = tx.QueryRowContext(ctx, `
SELECT COALESCE(last_video_report_at, last_signal_at) FROM system_device_health_snapshots
WHERE resource_type = 'camera' AND resource_id = ?`, cameraID).Scan(&last)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if last.Valid && !observed.After(last.Time) {
			return nil
		}
	}
	var positiveAt sql.NullTime
	if signal.Quality == nil || signal.Quality.State == domainsystem.VideoOK {
		positiveAt = sql.NullTime{Time: at, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, writeDeviceSignal, positiveAt, observed, signal.DvrID, positiveAt.Valid, cameraID); err != nil {
		return err
	}
	if signal.Quality != nil {
		if err := recordCameraQuality(ctx, tx, signal, observed); err != nil {
			return err
		}
		if err := r.observeVideoAlertTx(ctx, tx, signal, observed, now, changes); err != nil {
			return err
		}
	}
	if !positiveAt.Valid {
		return nil
	}
	ids, err := lockRecoveredDeviceAlerts(ctx, tx, signal.DvrID, signal.CameraID, at)
	if err != nil {
		return err
	}

	for _, id := range ids {
		item, updated, err := r.resolveWithHistoryTx(ctx, tx, id, portssystem.ResolveAlertParams{ResolvedAt: now.UTC().Truncate(time.Second)})
		if err != nil {
			return err
		}
		if updated {
			changes.Resolved = append(changes.Resolved, item)
		}
	}
	return nil
}

// Materialize at most the two open IDs before locking by primary key. A
// locking scan on idx_system_alerts_resolved could block unrelated devices.
// Recheck mutable fields after acquiring each lock, including repeated alerts.
func lockRecoveredDeviceAlerts(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, cameraID *uint64, at time.Time) ([]uint64, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT a.id FROM (
  SELECT id FROM system_alerts
  WHERE ((resource_type = 'dvr' AND resource_id = ? AND alert_type = 'DVR_OFFLINE')
      OR (resource_type = 'camera' AND resource_id = ? AND alert_type = 'CAMERA_OFFLINE'))
    AND resolved = 0
  LIMIT 2
) candidate STRAIGHT_JOIN system_alerts a FORCE INDEX (PRIMARY) ON a.id = candidate.id
WHERE a.resolved = 0 AND a.updated_at < ? AND CAST(a.source AS BINARY) IN ('vms-engine','vms-gateway')
  AND NOT `+manualLoginHold+`
ORDER BY a.id FOR UPDATE OF a`, dvrID, nullableUint64Value(cameraID), at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

var _ portssystem.DeviceConnectivityRepository = (*Repository)(nil)
