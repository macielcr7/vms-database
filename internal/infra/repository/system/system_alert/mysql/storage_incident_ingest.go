package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type storageIncidentAlert struct {
	alertID   uint64
	cameraID  uint64
	channel   uint32
	startedAt time.Time
}

// syncStorageIncident runs after the caller has locked dvr_storage_health,
// which serializes reports for this DVR without locking alert rows in a
// different order from their normal resolver.
func (r *Repository) syncStorageIncident(ctx context.Context, tx *mysqldb.Tx, dvrID, condominiumID uint64, now time.Time) error {
	var incidentID uint64
	var mutedUntil sql.NullTime
	err := tx.QueryRowContext(ctx, `
SELECT id, muted_until
FROM storage_incidents
WHERE dvr_id=? AND condominium_id=? AND recovered_at IS NULL
ORDER BY id DESC LIMIT 1 FOR UPDATE`, dvrID, condominiumID).Scan(&incidentID, &mutedUntil)
	hasIncident := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	active, err := loadUnassociatedStorageIncidentAlerts(ctx, tx, dvrID, condominiumID)
	if err != nil {
		return err
	}
	if !hasIncident {
		if len(active) == 0 {
			return nil
		}
		openedAt := active[0].startedAt
		for _, alert := range active[1:] {
			if alert.startedAt.Before(openedAt) {
				openedAt = alert.startedAt
			}
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO storage_incidents (dvr_id,condominium_id,opened_at) VALUES(?,?,?)`, dvrID, condominiumID, openedAt)
		if err != nil {
			return err
		}
		incidentID, err = storageIncidentLastInsertID(result)
		if err != nil {
			return err
		}
		if err := insertStorageIncidentMembers(ctx, tx, incidentID, active); err != nil {
			return err
		}
		return insertStorageIncidentEvent(ctx, tx, incidentID, "opened", now, storageIncidentNotify(mutedUntil, now))
	}

	changed := false
	if len(active) > 0 {
		if err := insertStorageIncidentMembers(ctx, tx, incidentID, active); err != nil {
			return err
		}
		changed = true
	}

	// Only an explicit resolution ends an existing member. A catalog timestamp
	// change can make an old alert ineligible for a new scope, but is not proof
	// that an already-associated alert was repaired.
	ended, err := tx.ExecContext(ctx, `
UPDATE storage_incident_members m
JOIN system_alerts a ON a.id=m.alert_id
JOIN storage_incidents i ON i.id=m.incident_id
SET m.ended_at=COALESCE(a.resolved_at, ?)
WHERE m.incident_id=? AND m.ended_at IS NULL AND a.resolved=1
  AND NOT EXISTS (
    SELECT 1 FROM system_storage_alert_state s
    WHERE s.resource_type=a.resource_type AND s.resource_id=a.resource_id
      AND s.dvr_id=i.dvr_id AND s.active_alert_id=m.alert_id
  )`, now, incidentID)
	if err != nil {
		return err
	}
	endedCount, err := ended.RowsAffected()
	if err != nil {
		return err
	}
	changed = changed || endedCount > 0

	var openMembers uint64
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_incident_members WHERE incident_id=? AND ended_at IS NULL`, incidentID).Scan(&openMembers); err != nil {
		return err
	}
	if openMembers == 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE storage_incidents SET recovered_at=?,revision=revision+1 WHERE id=? AND recovered_at IS NULL`, now, incidentID); err != nil {
			return err
		}
		return insertStorageIncidentEvent(ctx, tx, incidentID, "recovered", now, storageIncidentNotify(mutedUntil, now))
	}
	if !changed {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE storage_incidents SET revision=revision+1 WHERE id=? AND recovered_at IS NULL`, incidentID); err != nil {
		return err
	}
	return insertStorageIncidentEvent(ctx, tx, incidentID, "updated", now, storageIncidentNotify(mutedUntil, now))
}

// Alerts already assigned to any incident are never transferred. The catalog
// freshness predicate admits only alerts created after the current DVR/camera
// binding, while exact resource checks prevent replay and cross-device matches.
func loadUnassociatedStorageIncidentAlerts(ctx context.Context, tx *mysqldb.Tx, dvrID, condominiumID uint64) ([]storageIncidentAlert, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT a.id, COALESCE(s.camera_id,0), IF(s.resource_type='camera',s.channel,0), a.created_at
FROM system_storage_alert_state s
JOIN system_alerts a ON a.id=s.active_alert_id AND a.resolved=0 AND a.source='vms-engine'
JOIN dvrs d ON d.id=s.dvr_id AND COALESCE(d.condominium_id,0)=?
LEFT JOIN cameras c ON s.resource_type='camera' AND c.id=s.camera_id AND c.id=s.resource_id
    AND c.dvr_id=d.id AND c.channel=s.channel
WHERE s.dvr_id=? AND s.active_alert_id IS NOT NULL
  AND a.created_at >= IF(s.resource_type='camera', GREATEST(d.updated_at, COALESCE(c.updated_at,d.updated_at)), d.updated_at)
  AND NOT EXISTS (SELECT 1 FROM storage_incident_members m WHERE m.alert_id=a.id)
  AND ((s.resource_type='dvr' AND s.resource_id=d.id AND a.alert_type='DVR_STORAGE_FAILURE'
        AND a.resource_type='dvr' AND a.resource_id=d.id)
    OR (s.resource_type='camera' AND c.id IS NOT NULL AND a.alert_type='CAMERA_RECORDING_STOPPED'
        AND a.resource_type='camera' AND a.resource_id=c.id))
ORDER BY a.created_at,a.id`, condominiumID, dvrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	alerts := make([]storageIncidentAlert, 0)
	for rows.Next() {
		var alert storageIncidentAlert
		if err := rows.Scan(&alert.alertID, &alert.cameraID, &alert.channel, &alert.startedAt); err != nil {
			return nil, err
		}
		alert.startedAt = alert.startedAt.UTC()
		alerts = append(alerts, alert)
	}
	return alerts, rows.Err()
}

func insertStorageIncidentMembers(ctx context.Context, tx *mysqldb.Tx, incidentID uint64, alerts []storageIncidentAlert) error {
	if len(alerts) == 0 {
		return nil
	}
	args := make([]any, 0, 6*len(alerts))
	for _, alert := range alerts {
		args = append(args, incidentID, alert.alertID, alert.cameraID, alert.channel, alert.startedAt, nil)
	}
	placeholders := strings.Repeat("(?,?,?,?,?,?),", len(alerts)-1) + "(?,?,?,?,?,?)"
	_, err := tx.ExecContext(ctx, `INSERT INTO storage_incident_members
(incident_id,alert_id,camera_id,channel,started_at,ended_at) VALUES `+placeholders, args...)
	return err
}

func insertStorageIncidentEvent(ctx context.Context, tx *mysqldb.Tx, incidentID uint64, action string, at time.Time, notify bool) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO storage_incident_events
(incident_id,actor_id,action,comment,created_at,notification) VALUES(?,0,?,'',?,?)`, incidentID, action, at.UTC(), notify)
	return err
}

func storageIncidentNotify(mutedUntil sql.NullTime, now time.Time) bool {
	return !mutedUntil.Valid || !mutedUntil.Time.After(now)
}

func storageIncidentLastInsertID(result sql.Result) (uint64, error) {
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, portscommon.ErrConflict
	}
	return uint64(id), nil
}
