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
)

const upsertDeviceHealthSnapshotQuery = `
INSERT INTO system_device_health_snapshots (
  resource_type, resource_id, name, status, snapshot_source, manufacturer, model, serial_number,
  firmware_version, dvr_id, channel, recording_enabled, streaming_enabled, continuous_stream_enabled, captured_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP())
ON DUPLICATE KEY UPDATE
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

const selectDeviceHealthSnapshotByResourceQuery = `
SELECT
  id, resource_type, resource_id, name, status, snapshot_source, manufacturer, model, serial_number,
  firmware_version, dvr_id, channel, recording_enabled, streaming_enabled, continuous_stream_enabled, captured_at
FROM system_device_health_snapshots
WHERE resource_type = ?
  AND resource_id = ?
LIMIT 1
`

func (r *Repository) GetDeviceHealthSnapshots(ctx context.Context, refs []domainsystem.DeviceHealthSnapshotRef) ([]domainsystem.DeviceHealthSnapshot, error) {
	if len(refs) == 0 {
		return []domainsystem.DeviceHealthSnapshot{}, nil
	}

	query := strings.Builder{}
	query.WriteString(`
SELECT
  id, resource_type, resource_id, name, status, snapshot_source, manufacturer, model, serial_number,
  firmware_version, dvr_id, channel, recording_enabled, streaming_enabled, continuous_stream_enabled, captured_at
FROM system_device_health_snapshots
WHERE `)

	args := make([]any, 0, len(refs)*2)
	for index, ref := range refs {
		if index > 0 {
			query.WriteString(" OR ")
		}
		query.WriteString("(resource_type = ? AND resource_id = ?)")
		args = append(args, ref.ResourceType, ref.ResourceID)
	}

	rows, err := r.db.QueryContext(ctx, query.String(), args...)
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
