package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// The caller owns the DVR and camera row locks and has rejected duplicate
// and out-of-order observations. No process-local state survives failover.
func (r *Repository) observeVideoAlertTx(ctx context.Context, tx *mysqldb.Tx, signal portssystem.DeviceSignal, observed, now time.Time, changes *portssystem.DeviceAlertChanges) error {
	var s domainsystem.VideoAlertState
	var dvrID uint64
	var channel uint32
	var activeID sql.NullInt64
	var manuallyResolved bool
	id := *signal.CameraID
	err := tx.QueryRowContext(ctx, `
SELECT dvr_id, channel, observed_at, profile, mode, unavailable_windows, loss_windows, slow_windows, healthy_windows,
       main_tcp_fps, main_tcp_samples, main_mjpeg_fps, main_mjpeg_samples,
       sub_tcp_fps, sub_tcp_samples, sub_mjpeg_fps, sub_mjpeg_samples, active_alert_id, COALESCE(a.resolved, 0)
FROM system_camera_video_alert_state s
LEFT JOIN system_alerts a ON a.id = s.active_alert_id
WHERE s.camera_id = ? FOR UPDATE`, id).Scan(
		&dvrID, &channel, &s.ObservedAt, &s.Profile, &s.Mode, &s.Unavailable, &s.Loss, &s.Slow, &s.Healthy,
		&s.MainTCP.FPS, &s.MainTCP.Samples, &s.MainMJPEG.FPS, &s.MainMJPEG.Samples,
		&s.SubTCP.FPS, &s.SubTCP.Samples, &s.SubMJPEG.FPS, &s.SubMJPEG.Samples, &activeID, &manuallyResolved)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if dvrID != signal.DvrID || channel != *signal.Channel {
		s = domainsystem.VideoAlertState{}
	}
	// Automatic resolution clears active_alert_id in this transaction.
	// A resolved alert still linked here was closed by an operator.
	if manuallyResolved {
		s.RelearnFPS()
		activeID = sql.NullInt64{}
	}
	change := s.Observe(*signal.Quality, observed)
	switch {
	case change.Reason != "":
		activeID, err = openOrEscalateVideoTx(ctx, tx, signal, activeID, change, changes)
		if err != nil {
			return err
		}
	case change.Recovered && activeID.Valid:
		if err := r.recoverVideoTx(ctx, tx, id, uint64(activeID.Int64), now, changes); err != nil {
			return err
		}
		activeID = sql.NullInt64{}
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO system_camera_video_alert_state (
  camera_id, dvr_id, channel, observed_at, profile, mode, unavailable_windows, loss_windows, slow_windows, healthy_windows,
  main_tcp_fps, main_tcp_samples, main_mjpeg_fps, main_mjpeg_samples,
  sub_tcp_fps, sub_tcp_samples, sub_mjpeg_fps, sub_mjpeg_samples, active_alert_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  dvr_id = VALUES(dvr_id), channel = VALUES(channel), observed_at = VALUES(observed_at),
  profile = VALUES(profile), mode = VALUES(mode), unavailable_windows = VALUES(unavailable_windows),
  loss_windows = VALUES(loss_windows), slow_windows = VALUES(slow_windows), healthy_windows = VALUES(healthy_windows),
  main_tcp_fps = VALUES(main_tcp_fps), main_tcp_samples = VALUES(main_tcp_samples),
  main_mjpeg_fps = VALUES(main_mjpeg_fps), main_mjpeg_samples = VALUES(main_mjpeg_samples),
  sub_tcp_fps = VALUES(sub_tcp_fps), sub_tcp_samples = VALUES(sub_tcp_samples),
  sub_mjpeg_fps = VALUES(sub_mjpeg_fps), sub_mjpeg_samples = VALUES(sub_mjpeg_samples),
  active_alert_id = VALUES(active_alert_id)`,
		id, signal.DvrID, *signal.Channel, s.ObservedAt, s.Profile, s.Mode, s.Unavailable, s.Loss, s.Slow, s.Healthy,
		s.MainTCP.FPS, s.MainTCP.Samples, s.MainMJPEG.FPS, s.MainMJPEG.Samples,
		s.SubTCP.FPS, s.SubTCP.Samples, s.SubMJPEG.FPS, s.SubMJPEG.Samples, activeID)
	return err
}

func openOrEscalateVideoTx(ctx context.Context, tx *mysqldb.Tx, signal portssystem.DeviceSignal, owned sql.NullInt64, change domainsystem.VideoAlertTransition, changes *portssystem.DeviceAlertChanges) (sql.NullInt64, error) {
	message := change.Message(*signal.Quality)
	var id int64
	var source, severity string
	err := tx.QueryRowContext(ctx, `
SELECT id, source, severity FROM system_alerts FORCE INDEX (idx_system_alerts_resource_type_open)
WHERE resource_type = 'camera' AND resource_id = ? AND alert_type = 'VIDEO_DEGRADED' AND resolved = 0
ORDER BY id DESC LIMIT 1 FOR UPDATE`, *signal.CameraID).Scan(&id, &source, &severity)
	if errors.Is(err, sql.ErrNoRows) {
		kind := "camera"
		alert, err := insertOpenAlertTx(ctx, tx, domainsystem.AlertUpsertParams{
			AlertType: domainsystem.VideoDegraded, Severity: change.Severity, Title: "Camera video degraded",
			Message: message, Source: "vms-engine", ResourceType: &kind, ResourceID: signal.CameraID,
		})
		if err != nil {
			return owned, err
		}
		changes.Opened = &alert
		return sql.NullInt64{Int64: int64(alert.ID), Valid: true}, nil
	}
	if err != nil {
		return owned, err
	}
	// An operator may have closed our incident and opened a replacement.
	if !owned.Valid || id != owned.Int64 || source != "vms-engine" ||
		severity != string(domainsystem.AlertSeverityMedium) || change.Severity != domainsystem.AlertSeverityHigh {
		return owned, nil
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE system_alerts SET severity = 'high', message = ?, updated_at = UTC_TIMESTAMP() WHERE id = ?`, message, id); err != nil {
		return owned, err
	}
	alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery, id))
	if err != nil {
		return owned, err
	}
	if _, err := syncEventForAlertTx(ctx, tx, alert); err != nil {
		return owned, err
	}
	if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeRepeated); err != nil {
		return owned, err
	}
	// The locked medium -> high update is the deduplication point across replicas.
	changes.Escalated = &alert
	return owned, nil
}

func (r *Repository) recoverVideoTx(ctx context.Context, tx *mysqldb.Tx, cameraID, alertID uint64, now time.Time, changes *portssystem.DeviceAlertChanges) error {
	// Only annotate an incident actually opened by this detector. Resolve and
	// synchronize history before releasing the same row lock.
	result, err := tx.ExecContext(ctx, `
UPDATE system_alerts SET message = CONCAT(message, ' resolution=auto')
WHERE id = ? AND resolved = 0 AND alert_type = 'VIDEO_DEGRADED' AND source = 'vms-engine'
  AND resource_type = 'camera' AND resource_id = ?`, alertID, cameraID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	alert, updated, err := r.resolveWithHistoryTx(ctx, tx, alertID, portssystem.ResolveAlertParams{ResolvedAt: now.UTC().Truncate(time.Second)})
	if err != nil {
		return err
	}
	if updated {
		changes.Resolved = append(changes.Resolved, alert)
	}
	return nil
}
