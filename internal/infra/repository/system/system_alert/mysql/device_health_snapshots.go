package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const upsertDeviceHealthSnapshotQuery = `
INSERT INTO system_device_health_snapshots (
  resource_type, resource_id, name, status, snapshot_source, manufacturer, model, serial_number,
  firmware_version, dvr_id, channel, recording_enabled, streaming_enabled, continuous_stream_enabled, captured_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP())
ON DUPLICATE KEY UPDATE
  last_signal_at = IF((dvr_id <=> VALUES(dvr_id)) AND (channel <=> VALUES(channel)), last_signal_at, NULL),
  name = VALUES(name),
  status = VALUES(status),
  snapshot_source = VALUES(snapshot_source),
  manufacturer = VALUES(manufacturer),
  model = VALUES(model),
  serial_number = VALUES(serial_number),
  firmware_version = VALUES(firmware_version),
  dvr_id = VALUES(dvr_id),
  channel = VALUES(channel),
  recording_enabled = VALUES(recording_enabled),
  streaming_enabled = VALUES(streaming_enabled),
  continuous_stream_enabled = VALUES(continuous_stream_enabled),
  captured_at = UTC_TIMESTAMP(),
  updated_at = UTC_TIMESTAMP()
`

// Never display a signal against a new catalog binding or an equal/newer
// open outage. Check the actual alert type independently of other alerts
// in the same device's timeline. All checks share the batch read snapshot.
var selectDeviceHealthSnapshots = `
SELECT
  s.id, s.resource_type, s.resource_id, s.name, s.status, s.snapshot_source, s.manufacturer, s.model, s.serial_number,
  s.firmware_version, s.dvr_id, s.channel, s.recording_enabled, s.streaming_enabled, s.continuous_stream_enabled, s.captured_at,
  CASE WHEN d.updated_at < s.last_signal_at
    AND (s.resource_type = 'dvr' OR c.updated_at < s.last_signal_at)
    AND (q.video_state IS NULL OR q.video_state = 'ok')
    AND NOT EXISTS (SELECT 1 FROM system_alerts a
                    WHERE a.resource_type = 'dvr' AND a.resource_id = IF(s.resource_type = 'dvr', s.resource_id, s.dvr_id)
                      AND a.alert_type = 'DVR_OFFLINE' AND a.resolved = 0
                      AND (a.updated_at >= s.last_signal_at OR (s.resource_type = 'dvr' AND ` + manualLoginHold + `)))
    AND (s.resource_type = 'dvr' OR NOT EXISTS (
        SELECT 1 FROM system_alerts a WHERE a.resource_type = 'camera' AND a.resource_id = s.resource_id
          AND a.alert_type = 'CAMERA_OFFLINE' AND a.resolved = 0 AND a.updated_at >= s.last_signal_at))
    THEN s.last_signal_at END,
  q.observed_at, q.video_state, q.profile, q.mode, q.fps, q.bitrate_kbps, q.dropped_packets, q.window_ms,
  CASE WHEN s.resource_type = 'camera' THEN EXISTS (
    SELECT 1 FROM system_alerts v
    WHERE v.resource_type = 'camera' AND v.resource_id = s.resource_id
      AND v.alert_type = 'VIDEO_DEGRADED' AND v.source = 'vms-engine' AND v.resolved = 0
  ) END,
  EXISTS (SELECT 1 FROM system_alerts o
          WHERE o.resource_type = s.resource_type AND o.resource_id = s.resource_id
            AND o.alert_type = IF(s.resource_type = 'dvr', 'DVR_OFFLINE', 'CAMERA_OFFLINE') AND o.resolved = 0),
  ` + storageSnapshotColumns("d") + `
FROM system_device_health_snapshots s
LEFT JOIN dvrs d ON d.id = IF(s.resource_type = 'dvr', s.resource_id, s.dvr_id) AND d.status = 'active'
LEFT JOIN cameras c ON s.resource_type = 'camera' AND c.id = s.resource_id
  AND c.dvr_id = d.id AND c.channel = s.channel AND c.status = 'active'
LEFT JOIN system_camera_video_quality_hours q ON q.camera_id = c.id
  AND q.hour_slot = MOD(TIMESTAMPDIFF(HOUR, '1970-01-01', s.last_video_report_at), 720)
  AND q.dvr_id = d.id AND q.channel = c.channel AND q.observed_at = s.last_video_report_at
  AND TIMESTAMPDIFF(SECOND, GREATEST(c.updated_at, d.updated_at), q.observed_at) > 0
  AND TIMESTAMPDIFF(HOUR, q.hour_start, UTC_TIMESTAMP()) < 720
` + dvrStorageSnapshotJoin("d", "s.resource_type = 'dvr'") + `
WHERE `

var selectDeviceHealthSnapshotByResourceQuery = selectDeviceHealthSnapshots + `
  s.resource_type = ?
  AND s.resource_id = ?
LIMIT 1
`

func (r *Repository) GetDeviceHealthSnapshots(ctx context.Context, refs []domainsystem.DeviceHealthSnapshotRef) ([]domainsystem.DeviceHealthSnapshot, error) {
	return r.GetDeviceHealthSnapshotsInScope(ctx, refs, 0)
}

// GetDeviceHealthSnapshotsInScope reads snapshots and storage data for the given condominium.
func (r *Repository) GetDeviceHealthSnapshotsInScope(ctx context.Context, refs []domainsystem.DeviceHealthSnapshotRef, condominiumID uint64) ([]domainsystem.DeviceHealthSnapshot, error) {
	return getDeviceHealthSnapshots(ctx, r.db, refs, condominiumID)
}

type snapshotReader interface {
	QueryContext(context.Context, string, ...any) (*mysqldb.Rows, error)
}

func getDeviceHealthSnapshots(ctx context.Context, reader snapshotReader, refs []domainsystem.DeviceHealthSnapshotRef, condominiumID uint64) ([]domainsystem.DeviceHealthSnapshot, error) {
	if len(refs) == 0 {
		return []domainsystem.DeviceHealthSnapshot{}, nil
	}

	query := strings.Builder{}
	query.WriteString(selectDeviceHealthSnapshots)

	args := make([]any, 0, 1+len(refs)*2)
	if condominiumID != 0 {
		// Snapshot metadata can still refer to the previous DVR after a camera
		// moves. Resolve the scope against the current catalog.
		query.WriteString(`EXISTS (
  SELECT 1 FROM dvrs scoped
  WHERE scoped.condominium_id = ? AND scoped.id = CASE WHEN s.resource_type = 'dvr' THEN s.resource_id
    ELSE (SELECT dvr_id FROM cameras WHERE id = s.resource_id) END
) AND `)
		args = append(args, condominiumID)
	}
	query.WriteString("(")
	for index, ref := range refs {
		if index > 0 {
			query.WriteString(" OR ")
		}
		query.WriteString("(s.resource_type = ? AND s.resource_id = ?)")
		args = append(args, ref.ResourceType, ref.ResourceID)
	}
	query.WriteString(")")

	rows, err := reader.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := make(map[string]domainsystem.DeviceHealthSnapshot, len(refs))
	for rows.Next() {
		item, err := scanDeviceHealthSnapshot(rows)
		if err != nil {
			return nil, err
		}
		found[deviceHealthSnapshotKey(item.ResourceType, item.ResourceID)] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]domainsystem.DeviceHealthSnapshot, 0, len(found))
	for _, ref := range refs {
		if item, ok := found[deviceHealthSnapshotKey(ref.ResourceType, ref.ResourceID)]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

func (r *Repository) UpsertDeviceHealthSnapshots(ctx context.Context, items []domainsystem.DeviceHealthSnapshot) ([]domainsystem.DeviceHealthSnapshot, error) {
	if len(items) == 0 {
		return []domainsystem.DeviceHealthSnapshot{}, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	out := make([]domainsystem.DeviceHealthSnapshot, 0, len(items))
	for _, item := range items {
		if _, err := tx.ExecContext(
			ctx,
			upsertDeviceHealthSnapshotQuery,
			item.ResourceType,
			item.ResourceID,
			item.Name,
			item.Status,
			item.Source,
			nullableStringValue(item.Manufacturer),
			nullableStringValue(item.Model),
			nullableStringValue(item.SerialNumber),
			nullableStringValue(item.FirmwareVersion),
			nullableUint64Value(item.DvrID),
			nullableUint32Value(item.Channel),
			nullableBoolValue(item.RecordingEnabled),
			nullableBoolValue(item.StreamingEnabled),
			nullableBoolValue(item.ContinuousStreamEnabled),
		); err != nil {
			return nil, err
		}

		snapshot, err := scanDeviceHealthSnapshot(tx.QueryRowContext(ctx, selectDeviceHealthSnapshotByResourceQuery, item.ResourceType, item.ResourceID))
		if err != nil {
			return nil, err
		}
		out = append(out, snapshot)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func scanDeviceHealthSnapshot(scanner rowScanner) (domainsystem.DeviceHealthSnapshot, error) {
	var (
		item                    domainsystem.DeviceHealthSnapshot
		manufacturer            sql.NullString
		model                   sql.NullString
		serialNumber            sql.NullString
		firmwareVersion         sql.NullString
		dvrID                   sql.NullInt64
		channel                 sql.NullInt64
		recordingEnabled        sql.NullBool
		streamingEnabled        sql.NullBool
		continuousStreamEnabled sql.NullBool
		capturedAt              time.Time
		lastSignalAt            sql.NullTime
		observedAt              sql.NullTime
		state, profile, mode    sql.NullString
		fps                     sql.NullFloat64
		bitrate, drops, window  sql.NullInt64
		degradationOpen         sql.NullBool
		connectivityOpen        sql.NullBool
		storage                 storageSnapshotRow
	)

	if err := scanner.Scan(
		&item.ID,
		&item.ResourceType,
		&item.ResourceID,
		&item.Name,
		&item.Status,
		&item.Source,
		&manufacturer,
		&model,
		&serialNumber,
		&firmwareVersion,
		&dvrID,
		&channel,
		&recordingEnabled,
		&streamingEnabled,
		&continuousStreamEnabled,
		&capturedAt,
		&lastSignalAt,
		&observedAt, &state, &profile, &mode, &fps, &bitrate, &drops, &window,
		&degradationOpen, &connectivityOpen,
		&storage.state, &storage.observedAt, &storage.diskCount, &storage.failedDisks, &storage.lastState, &storage.lastAt, &storage.current,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.DeviceHealthSnapshot{}, portscommon.ErrNotFound
		}
		return domainsystem.DeviceHealthSnapshot{}, err
	}

	item.Manufacturer = nullStringPtr(manufacturer)
	item.Model = nullStringPtr(model)
	item.SerialNumber = nullStringPtr(serialNumber)
	item.FirmwareVersion = nullStringPtr(firmwareVersion)
	item.DvrID = nullUint64Ptr(dvrID)
	item.Channel = nullUint32Ptr(channel)
	item.RecordingEnabled = nullBoolPtr(recordingEnabled)
	item.StreamingEnabled = nullBoolPtr(streamingEnabled)
	item.ContinuousStreamEnabled = nullBoolPtr(continuousStreamEnabled)
	item.CapturedAt = capturedAt.UTC()
	item.VideoDegradationOpen = nullBoolPtr(degradationOpen)
	item.ConnectivityAlertOpen = nullBoolPtr(connectivityOpen)
	item.Storage = storage.value()
	if lastSignalAt.Valid {
		value := lastSignalAt.Time.UTC()
		item.LastSignalAt = &value
	}
	if observedAt.Valid && (state.String != domainsystem.VideoOK || lastSignalAt.Valid) {
		item.Quality = &domainsystem.VideoQuality{
			State: state.String, Profile: profile.String, Mode: mode.String,
			FPS: fps.Float64, BitrateKbps: uint32(bitrate.Int64), DroppedPackets: uint64(drops.Int64),
			WindowMS: uint32(window.Int64), ObservedAt: observedAt.Time.UTC(),
		}
	}
	return item, nil
}

func nullableUint32Value(value *uint32) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableBoolValue(value *bool) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullStringPtr(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	out := value.String
	return &out
}

func nullUint64Ptr(value sql.NullInt64) *uint64 {
	if !value.Valid {
		return nil
	}
	out := uint64(value.Int64)
	return &out
}

func nullUint32Ptr(value sql.NullInt64) *uint32 {
	if !value.Valid {
		return nil
	}
	out := uint32(value.Int64)
	return &out
}

func nullBoolPtr(value sql.NullBool) *bool {
	if !value.Valid {
		return nil
	}
	out := value.Bool
	return &out
}

func deviceHealthSnapshotKey(resourceType string, resourceID uint64) string {
	return resourceType + ":" + strconv.FormatUint(resourceID, 10)
}
