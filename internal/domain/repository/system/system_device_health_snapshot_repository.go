package system

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type SystemDeviceHealthSnapshotRepository interface {
	GetDeviceHealthSnapshots(ctx context.Context, refs []domainsystem.DeviceHealthSnapshotRef) ([]domainsystem.DeviceHealthSnapshot, error)
	UpsertDeviceHealthSnapshots(ctx context.Context, items []domainsystem.DeviceHealthSnapshot) ([]domainsystem.DeviceHealthSnapshot, error)
}

// SystemDeviceHealthSnapshotBulkRepository writes a bounded batch without reading it back.
type SystemDeviceHealthSnapshotBulkRepository interface {
	UpsertDeviceHealthSnapshotsCompact(ctx context.Context, items []domainsystem.DeviceHealthSnapshot) error
}
