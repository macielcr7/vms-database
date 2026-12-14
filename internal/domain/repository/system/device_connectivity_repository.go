package system

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

// DeviceSignal is a new SDK login or a live camera observation.
type DeviceSignal struct {
	DvrID         uint64
	CameraID      *uint64
	Channel       *uint32
	CondominiumID uint64
	ObservedAt    time.Time
	Quality       *domainsystem.VideoQuality
}

// DeviceAlertChanges contains only transitions committed by one observation.
type DeviceAlertChanges struct {
	Opened    *domainsystem.Alert
	Escalated *domainsystem.Alert
	Resolved  []domainsystem.Alert
}

// DeviceConnectivityRepository records one observation and all dependent changes.
type DeviceConnectivityRepository interface {
	ReportDeviceConnectivity(context.Context, DeviceSignal) (DeviceAlertChanges, error)
}
