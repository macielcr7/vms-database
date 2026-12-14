package system

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

// DeviceStorageReport binds storage and recording observations to one DVR.
type DeviceStorageReport struct {
	DvrID         uint64
	CondominiumID uint64
	Storage       domainsystem.DeviceStorage
	Channels      []domainsystem.StorageChannel
}

// DeviceStorageRepository stores the latest observations for an active DVR.
type DeviceStorageRepository interface {
	ReportDeviceStorage(ctx context.Context, report DeviceStorageReport) (StorageAlertChanges, error)
}

// StorageAlertChanges holds the alert transitions committed with a report.
type StorageAlertChanges struct {
	Opened   []domainsystem.Alert
	Resolved []domainsystem.Alert
}
