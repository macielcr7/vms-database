package mysql

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const (
	videoReceptionAlertTitle   = "Perda de pacotes na transmissão ao vivo"
	videoReceptionAlertMessage = "O navegador detectou perda recorrente de pacotes WebRTC. Verifique a rede do operador e compare com os indicadores do Engine."
	videoReceptionPurgeLimit   = 5000
)

type receptionCamera struct {
	id, dvrID uint64
}

type receptionLiveSession struct {
	id, cameraID, dvrID uint64

	effectiveProfile sql.NullString
	expiresAt        time.Time

	createdAt  time.Time
	switchedAt sql.NullTime
}

type receptionCameraAlert struct {
	activeID sql.NullInt64
	alert    *domainsystem.Alert
	touched  bool
}

// ReportVideoReception persists only observations that belong to an active
// live session owned by userID in the requested condominium. Camera locks are
// acquired by ID before session locks, serializing each camera's alert state
// across repository instances.
func (r *Repository) ReportVideoReception(ctx context.Context, userID, condominiumID uint64, samples []domainsystem.ReceptionSample) (domainsystem.ReceptionResult, error) {
	result := domainsystem.ReceptionResult{}
	if userID == 0 || len(samples) == 0 || len(samples) > domainsystem.MaxReceptionBatch {
		return result, nil
	}

	// Discard malformed records before taking locks. Freshness is checked again
	// against the database clock after all relevant rows are locked.
	candidateCameras := make(map[uint64]struct{})
	for _, sample := range samples {
		if !receptionSampleHasValidShape(sample) {
			continue
		}
		candidateCameras[sample.CameraID] = struct{}{}
	}
	if len(candidateCameras) == 0 {
		return result, nil
	}
	cameraIDs := make([]uint64, 0, len(candidateCameras))
	for id := range candidateCameras {
		cameraIDs = append(cameraIDs, id)
	}
	sort.Slice(cameraIDs, func(i, j int) bool { return cameraIDs[i] < cameraIDs[j] })

	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		cameras, err := lockReceptionCameras(ctx, tx, cameraIDs, condominiumID)
		if err != nil || len(cameras) == 0 {
			return err
		}

		// Lock all session rows in stable order before reading the DB clock.
		sessionIDsSet := make(map[uint64]struct{})
		for _, sample := range samples {
			if _, ok := cameras[sample.CameraID]; ok && receptionSampleHasValidShape(sample) {
				sessionIDsSet[sample.SessionID] = struct{}{}
			}
		}
		sessionIDs := make([]uint64, 0, len(sessionIDsSet))
		for id := range sessionIDsSet {
			sessionIDs = append(sessionIDs, id)
		}
		sort.Slice(sessionIDs, func(i, j int) bool { return sessionIDs[i] < sessionIDs[j] })
		liveSessions, err := lockReceptionSessions(ctx, tx, sessionIDs, userID)
		if err != nil || len(liveSessions) == 0 {
			return err
		}

		var now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
			return err
		}
		now = now.UTC()

		states, err := receptionStates(ctx, tx, sessionIDs)
		if err != nil {
			return err
		}

		ordered := make([]domainsystem.ReceptionSample, 0, len(samples))
		for _, sample := range samples {
			if _, ok := cameras[sample.CameraID]; ok {
				ordered = append(ordered, sample)
			}
		}
		sort.SliceStable(ordered, func(i, j int) bool {
			if ordered[i].CameraID != ordered[j].CameraID {
				return ordered[i].CameraID < ordered[j].CameraID
			}
			if !ordered[i].ObservedAt.Equal(ordered[j].ObservedAt) {
				return ordered[i].ObservedAt.Before(ordered[j].ObservedAt)
			}
			return ordered[i].SessionID < ordered[j].SessionID
		})

		batch := make([]domainsystem.ReceptionSample, 0, len(ordered))
		openedCandidates := make(map[uint64]bool)
		healthyCandidates := make(map[uint64]bool)
		for _, sample := range ordered {
			session, ok := liveSessions[sample.SessionID]
			state := states[sample.SessionID]
			if !ok || !sample.ValidAt(now) || session.cameraID != sample.CameraID ||
				cameras[sample.CameraID].dvrID != session.dvrID || !session.expiresAt.After(now) ||
				!session.expiresAt.After(sample.ObservedAt) || !session.effectiveProfile.Valid || session.effectiveProfile.String != sample.Profile ||
				!sample.ObservedAt.After(session.createdAt) {
				continue
			}
			profileChangedAt := session.createdAt
			if session.switchedAt.Valid {
				profileChangedAt = session.switchedAt.Time
			}
			if !sample.ObservedAt.After(profileChangedAt) || sample.ObservedAt.Add(-time.Duration(sample.DurationMS)*time.Millisecond).Before(profileChangedAt.Add(-time.Second)) {
				continue
			}

			// A delayed report can be close to the previous sample on the
			// browser clock even after that detector stopped vetoing camera
			// recovery. Restart the streak, keeping replay and recovery guards.
			if state.ObservedAt.Before(now.Add(-domainsystem.MaxReceptionAge)) || !state.ObservedAt.After(profileChangedAt) {
				state.Losses, state.Healthy = 0, 0
			}
			accepted, checkOpen, recovered := state.Observe(sample)
			if !accepted {
				continue
			}
			batch = append(batch, sample)
			states[sample.SessionID] = state
			result.Accepted++

			if checkOpen {
				openedCandidates[sample.CameraID] = true
			}
			// Defer camera-wide alert changes until every sample in the batch has
			// updated its session state. A later sample can still veto recovery.
			if recovered || (!state.Degraded && state.Healthy >= 3) {
				healthyCandidates[sample.CameraID] = true
			}
		}

		if err := saveReceptionBatch(ctx, tx, batch, states); err != nil {
			return err
		}
		if len(openedCandidates) == 0 && len(healthyCandidates) == 0 {
			return nil
		}
		active, err := receptionIncidents(ctx, tx, cameraIDs)
		if err != nil {
			return err
		}
		for _, cameraID := range cameraIDs {
			if !openedCandidates[cameraID] && !(healthyCandidates[cameraID] && active[cameraID]) {
				continue
			}
			state, err := loadVideoReceptionCameraAlert(ctx, tx, cameraID)
			if err != nil {
				return err
			}
			activeDegraded, err := hasActiveRecentVideoReception(ctx, tx, cameraID, now)
			if err != nil {
				return err
			}
			if activeDegraded {
				if openedCandidates[cameraID] {
					if err := ensureVideoReceptionAlert(ctx, tx, cameraID, state, &result); err != nil {
						return err
					}
				}
			} else if healthyCandidates[cameraID] {
				if err := r.recoverVideoReceptionAlert(ctx, tx, cameraID, now, state, &result); err != nil {
					return err
				}
			}
			if state.touched {
				if err := saveVideoReceptionCameraAlert(ctx, tx, cameraID, state.activeID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return domainsystem.ReceptionResult{}, err
	}
	return result, nil
}

// ListVideoReception returns the camera's hourly browser-side packet counters
// for at most 30 days. The condominium join is repeated on every data query so
// camera reassignment cannot expose another tenant's telemetry.
func (r *Repository) ListVideoReception(ctx context.Context, cameraID, condominiumID uint64, days uint32) (domainsystem.ReceptionHistory, error) {
	if cameraID == 0 {
		return domainsystem.ReceptionHistory{}, sql.ErrNoRows
	}
	if days > 30 {
		days = 30
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return domainsystem.ReceptionHistory{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var scopedID uint64
	if err := tx.QueryRowContext(ctx, `
SELECT c.id
FROM cameras c
JOIN dvrs d ON d.id = c.dvr_id
WHERE c.id = ? AND (? = 0 OR d.condominium_id = ?)`, cameraID, condominiumID, condominiumID).Scan(&scopedID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.ReceptionHistory{}, sql.ErrNoRows
		}
		return domainsystem.ReceptionHistory{}, err
	}

	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
		return domainsystem.ReceptionHistory{}, err
	}
	now = now.UTC()
	end := now.Truncate(time.Hour)
	start := end.AddDate(0, 0, -int(days)).Add(time.Hour)
	rows, err := tx.QueryContext(ctx, `
SELECT h.hour_start, h.profile, h.window_count, h.received_packets, h.lost_packets,
       h.loss_windows, h.last_observed_at
FROM system_camera_video_reception_hours h
JOIN cameras c ON c.id = h.camera_id
JOIN dvrs d ON d.id = c.dvr_id
WHERE h.camera_id = ? AND (? = 0 OR d.condominium_id = ?)
  AND h.hour_start >= ? AND h.hour_start <= ?
ORDER BY h.hour_start ASC, h.profile ASC`, cameraID, condominiumID, condominiumID, start, end)
	if err != nil {
		return domainsystem.ReceptionHistory{}, err
	}
	history := domainsystem.ReceptionHistory{Items: make([]domainsystem.ReceptionHour, 0)}
	for rows.Next() {
		var item domainsystem.ReceptionHour
		if err := rows.Scan(&item.HourStart, &item.Profile, &item.Windows, &item.Received, &item.Lost, &item.LossWindows, &item.LastObservedAt); err != nil {
			_ = rows.Close()
			return domainsystem.ReceptionHistory{}, err
		}
		item.HourStart = item.HourStart.UTC()
		item.LastObservedAt = item.LastObservedAt.UTC()
		history.Items = append(history.Items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return domainsystem.ReceptionHistory{}, err
	}
	if err := rows.Close(); err != nil {
		return domainsystem.ReceptionHistory{}, err
	}
	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM system_alerts a
  JOIN cameras c ON c.id = a.resource_id
  JOIN dvrs d ON d.id = c.dvr_id
  WHERE a.alert_type = ? AND a.source = ? AND a.resource_type = 'camera'
    AND a.resource_id = ? AND a.resolved = 0 AND (? = 0 OR d.condominium_id = ?)
)`, domainsystem.WebRTCPacketLoss, domainsystem.ReceptionSource, cameraID, condominiumID, condominiumID).Scan(&history.AlertOpen); err != nil {
		return domainsystem.ReceptionHistory{}, err
	}
	if err := tx.Commit(); err != nil {
		return domainsystem.ReceptionHistory{}, err
	}
	return history, nil
}

// PurgeVideoReception removes old telemetry in bounded batches. A scheduler
// should call this outside the report path, repeating while rows are deleted
// until it returns zero so backlogs larger than one batch are drained.
func (r *Repository) PurgeVideoReception(ctx context.Context, cutoff time.Time) (int64, error) {
	if cutoff.IsZero() {
		return 0, nil
	}
	cutoff = cutoff.UTC()
	var deleted int64
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		result, err := tx.ExecContext(ctx, `
DELETE FROM system_camera_video_reception_hours
WHERE hour_start < ?
ORDER BY hour_start ASC
LIMIT ?`, cutoff.Truncate(time.Hour), videoReceptionPurgeLimit)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		deleted += count

		result, err = tx.ExecContext(ctx, `
DELETE FROM system_camera_video_reception_sessions
WHERE observed_at < ?
ORDER BY observed_at ASC
LIMIT ?`, cutoff, videoReceptionPurgeLimit)
		if err != nil {
			return err
		}
		count, err = result.RowsAffected()
		if err != nil {
			return err
		}
		deleted += count
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}

func receptionSampleHasValidShape(sample domainsystem.ReceptionSample) bool {
	total := uint64(sample.Received) + uint64(sample.Lost)
	return sample.SessionID > 0 && sample.CameraID > 0 && (sample.Profile == "main" || sample.Profile == "sub") &&
		sample.DurationMS >= 4000 && sample.DurationMS <= 20000 && total >= 100 && total <= 1000000 && !sample.ObservedAt.IsZero()
}

func loadVideoReceptionCameraAlert(ctx context.Context, tx *mysqldb.Tx, cameraID uint64) (*receptionCameraAlert, error) {
	state := &receptionCameraAlert{}
	err := tx.QueryRowContext(ctx, `
SELECT active_alert_id
FROM system_camera_video_reception_alert_state
WHERE camera_id = ?
FOR UPDATE`, cameraID).Scan(&state.activeID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	stateExists := err == nil
	if state.activeID.Valid {
		alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery+` FOR UPDATE`, state.activeID.Int64))
		if err != nil && !errors.Is(err, portscommon.ErrNotFound) {
			return nil, err
		}
		if err == nil && isVideoReceptionAlert(alert, cameraID) && !alert.Resolved {
			state.alert = &alert
		} else {
			state.activeID = sql.NullInt64{}
			state.touched = stateExists
		}
	}
	if state.alert == nil {
		alert, err := scanAlert(tx.QueryRowContext(ctx, `
SELECT id, alert_type, severity, title, message, source, resource_type, resource_id,
       acknowledged, acknowledged_by, acknowledged_at, resolved, resolved_at, created_at, updated_at
FROM system_alerts
WHERE alert_type = ? AND source = ? AND resource_type = 'camera' AND resource_id = ? AND resolved = 0
ORDER BY id DESC
LIMIT 1
FOR UPDATE`, domainsystem.WebRTCPacketLoss, domainsystem.ReceptionSource, cameraID))
		if err == nil {
			state.alert = &alert
			state.activeID = sql.NullInt64{Int64: int64(alert.ID), Valid: true}
		} else if !errors.Is(err, portscommon.ErrNotFound) {
			return nil, err
		}
	}
	return state, nil
}

func isVideoReceptionAlert(alert domainsystem.Alert, cameraID uint64) bool {
	return alert.AlertType == domainsystem.WebRTCPacketLoss && alert.Source == domainsystem.ReceptionSource &&
		alert.ResourceType != nil && *alert.ResourceType == "camera" && alert.ResourceID != nil && *alert.ResourceID == cameraID
}

func ensureVideoReceptionAlert(ctx context.Context, tx *mysqldb.Tx, cameraID uint64, state *receptionCameraAlert, result *domainsystem.ReceptionResult) error {
	if state.alert != nil {
		return nil
	}
	kind := "camera"
	alert, err := insertOpenAlertTx(ctx, tx, domainsystem.AlertUpsertParams{
		AlertType:    domainsystem.WebRTCPacketLoss,
		Severity:     domainsystem.AlertSeverityMedium,
		Title:        videoReceptionAlertTitle,
		Message:      videoReceptionAlertMessage,
		Source:       domainsystem.ReceptionSource,
		ResourceType: &kind,
		ResourceID:   &cameraID,
	})
	if err != nil {
		return err
	}
	state.alert = &alert
	state.activeID = sql.NullInt64{Int64: int64(alert.ID), Valid: true}
	state.touched = true
	result.Opened = append(result.Opened, alert)
	return nil
}

func hasActiveRecentVideoReception(ctx context.Context, tx *mysqldb.Tx, cameraID uint64, now time.Time) (bool, error) {
	var activeDegraded bool
	err := tx.QueryRowContext(ctx, `
SELECT EXISTS (
  SELECT 1
  FROM system_camera_video_reception_sessions rs
  JOIN live_stream_sessions s ON s.id = rs.session_id
  WHERE rs.camera_id = ? AND rs.degraded = 1
    AND rs.observed_at >= ? AND rs.observed_at > COALESCE(s.stream_switched_at, s.created_at)
    AND rs.profile = s.effective_stream_type AND s.stopped_at IS NULL AND s.expires_at > ?
)`, cameraID, now.Add(-domainsystem.MaxReceptionAge), now).Scan(&activeDegraded)
	return activeDegraded, err
}

func (r *Repository) recoverVideoReceptionAlert(ctx context.Context, tx *mysqldb.Tx, cameraID uint64, now time.Time, state *receptionCameraAlert, result *domainsystem.ReceptionResult) error {
	if state.alert == nil || !state.activeID.Valid {
		return nil
	}
	alert, updated, err := r.resolveWithHistoryTx(ctx, tx, state.alert.ID, portssystem.ResolveAlertParams{ResolvedAt: now})
	if err != nil {
		return err
	}
	if updated {
		result.Resolved = append(result.Resolved, alert)
	}
	state.alert = nil
	state.activeID = sql.NullInt64{}
	state.touched = true
	return nil
}

func saveVideoReceptionCameraAlert(ctx context.Context, tx *mysqldb.Tx, cameraID uint64, alertID sql.NullInt64) error {
	_, err := tx.ExecContext(ctx, `
INSERT INTO system_camera_video_reception_alert_state (camera_id, active_alert_id)
VALUES (?, ?)
ON DUPLICATE KEY UPDATE active_alert_id = VALUES(active_alert_id)`, cameraID, alertID)
	return err
}

var _ portssystem.ReceptionWriter = (*Repository)(nil)
var _ portssystem.ReceptionReader = (*Repository)(nil)
