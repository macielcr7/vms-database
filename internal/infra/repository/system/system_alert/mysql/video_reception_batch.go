package mysql

import (
	"context"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// IDs have already been bounded, deduplicated and sorted. Only placeholders
// are interpolated in SQL. All values remain driver parameters.
func receptionKeys(ids []uint64) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.Repeat("?,", len(ids)-1) + "?", args
}

// A camera row serializes transitions even before the first receiver report.
// Reports that share a camera always acquire that lock before any session lock.
func lockReceptionCameras(ctx context.Context, tx *mysqldb.Tx, ids []uint64, scope uint64) (map[uint64]receptionCamera, error) {
	keys, args := receptionKeys(ids)
	rows, err := tx.QueryContext(ctx, `
SELECT c.id,c.dvr_id
FROM cameras c FORCE INDEX(PRIMARY)
STRAIGHT_JOIN dvrs d ON d.id=c.dvr_id
WHERE c.id IN (`+keys+`) AND (?=0 OR d.condominium_id=?)
ORDER BY c.id FOR UPDATE OF c`, append(args, scope, scope)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uint64]receptionCamera, len(ids))
	for rows.Next() {
		var camera receptionCamera
		if err := rows.Scan(&camera.id, &camera.dvrID); err != nil {
			return nil, err
		}
		out[camera.id] = camera
	}
	return out, rows.Err()
}

func lockReceptionSessions(ctx context.Context, tx *mysqldb.Tx, ids []uint64, userID uint64) (map[uint64]receptionLiveSession, error) {
	keys, args := receptionKeys(ids)
	rows, err := tx.QueryContext(ctx, `
SELECT id,camera_id,dvr_id,effective_stream_type,expires_at,created_at,stream_switched_at
FROM live_stream_sessions FORCE INDEX(PRIMARY)
WHERE id IN (`+keys+`) AND user_id=? AND stopped_at IS NULL
ORDER BY id FOR UPDATE`, append(args, userID)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uint64]receptionLiveSession, len(ids))
	for rows.Next() {
		var s receptionLiveSession
		if err := rows.Scan(&s.id, &s.cameraID, &s.dvrID, &s.effectiveProfile, &s.expiresAt, &s.createdAt, &s.switchedAt); err != nil {
			return nil, err
		}
		out[s.id] = s
	}
	return out, rows.Err()
}

// Read the detector snapshot only after all camera/session locks have been
// acquired. A missing row describes a new viewer with no previous windows.
func receptionStates(ctx context.Context, tx *mysqldb.Tx, ids []uint64) (map[uint64]domainsystem.ReceptionState, error) {
	keys, args := receptionKeys(ids)
	rows, err := tx.QueryContext(ctx, `
SELECT session_id,observed_at,profile,losses,healthy,degraded
FROM system_camera_video_reception_sessions WHERE session_id IN (`+keys+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uint64]domainsystem.ReceptionState, len(ids))
	for rows.Next() {
		var id uint64
		var state domainsystem.ReceptionState
		if err := rows.Scan(&id, &state.ObservedAt, &state.Profile, &state.Losses, &state.Healthy, &state.Degraded); err != nil {
			return nil, err
		}
		out[id] = state
	}
	return out, rows.Err()
}

// Healthy walls use one indexed look-up for all cameras instead of searching
// the alerts table for each tile on every report.
func receptionIncidents(ctx context.Context, tx *mysqldb.Tx, ids []uint64) (map[uint64]bool, error) {
	keys, args := receptionKeys(ids)
	rows, err := tx.QueryContext(ctx, `
SELECT camera_id FROM system_camera_video_reception_alert_state
WHERE camera_id IN (`+keys+`) AND active_alert_id IS NOT NULL`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uint64]bool)
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func saveReceptionBatch(ctx context.Context, tx *mysqldb.Tx, samples []domainsystem.ReceptionSample, states map[uint64]domainsystem.ReceptionState) error {
	if len(samples) == 0 {
		return nil
	}
	sessionArgs := make([]any, 0, len(samples)*7)
	hourArgs := make([]any, 0, len(samples)*7)
	for _, s := range samples {
		state := states[s.SessionID]
		sessionArgs = append(sessionArgs, s.SessionID, s.CameraID, state.ObservedAt.UTC(), state.Profile, state.Losses, state.Healthy, state.Degraded)
		hourArgs = append(hourArgs, s.CameraID, s.ObservedAt.UTC().Truncate(time.Hour), s.Profile, s.Received, s.Lost, s.LossWindow(), s.ObservedAt.UTC())
	}
	values := strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?,?),", len(samples)), ",")
	_, err := tx.ExecContext(ctx, `
INSERT INTO system_camera_video_reception_sessions
 (session_id,camera_id,observed_at,profile,losses,healthy,degraded)
VALUES `+values+` AS incoming
ON DUPLICATE KEY UPDATE
 camera_id=incoming.camera_id, observed_at=incoming.observed_at, profile=incoming.profile,
 losses=incoming.losses, healthy=incoming.healthy, degraded=incoming.degraded`, sessionArgs...)
	if err != nil {
		return err
	}
	hours := strings.TrimSuffix(strings.Repeat("(?,?,?,1,?,?,?,?),", len(samples)), ",")
	_, err = tx.ExecContext(ctx, `
INSERT INTO system_camera_video_reception_hours
 (camera_id,hour_start,profile,window_count,received_packets,lost_packets,loss_windows,last_observed_at)
VALUES `+hours+` AS incoming
ON DUPLICATE KEY UPDATE
 window_count=system_camera_video_reception_hours.window_count+1,
 received_packets=system_camera_video_reception_hours.received_packets+incoming.received_packets,
 lost_packets=system_camera_video_reception_hours.lost_packets+incoming.lost_packets,
 loss_windows=system_camera_video_reception_hours.loss_windows+incoming.loss_windows,
 last_observed_at=GREATEST(system_camera_video_reception_hours.last_observed_at,incoming.last_observed_at)`, hourArgs...)
	return err
}
