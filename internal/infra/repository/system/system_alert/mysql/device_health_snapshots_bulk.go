package mysql

import (
	"context"
	"fmt"
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// UpsertDeviceHealthSnapshotsCompact performs one atomic SQL statement per batch.
func (r *Repository) UpsertDeviceHealthSnapshotsCompact(ctx context.Context, items []domainsystem.DeviceHealthSnapshot) error {
	if len(items) == 0 {
		return nil
	}
	if len(items) > 500 {
		return fmt.Errorf("snapshot batch exceeds 500 items")
	}
	const row = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP())"
	query := strings.Replace(upsertDeviceHealthSnapshotQuery, "VALUES "+row, "VALUES "+strings.TrimSuffix(strings.Repeat(row+",", len(items)), ","), 1)
	args := make([]any, 0, len(items)*14)
	for _, item := range items {
		args = append(args, item.ResourceType, item.ResourceID, item.Name, item.Status, item.Source,
			nullableStringValue(item.Manufacturer), nullableStringValue(item.Model), nullableStringValue(item.SerialNumber),
			nullableStringValue(item.FirmwareVersion), nullableUint64Value(item.DvrID), nullableUint32Value(item.Channel),
			nullableBoolValue(item.RecordingEnabled), nullableBoolValue(item.StreamingEnabled), nullableBoolValue(item.ContinuousStreamEnabled))
	}
	_, err := r.db.ExecContext(ctx, query, args...)
	return err
}

var _ portssystem.SystemDeviceHealthSnapshotBulkRepository = (*Repository)(nil)
