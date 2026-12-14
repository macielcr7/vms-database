package system

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ListDeviceHealthEventsFilter struct {
	ResourceType string
	ResourceID   uint64
	Severity     *domainsystem.AlertSeverity
	State        *domainsystem.DeviceHealthEventState
	EventType    *domainsystem.DeviceHealthEventType
	StartAt      *time.Time
	EndAt        *time.Time
	Limit        uint32
	Offset       uint32
}

type SystemDeviceHealthEventRepository interface {
	ListDeviceHealthEvents(ctx context.Context, filter ListDeviceHealthEventsFilter) ([]domainsystem.DeviceHealthEvent, error)
	DeviceAvailability(context.Context, DeviceWindow) (DeviceAvailability, error)
}

// DeviceWindow deliberately excludes UI pagination and severity/state filters.
type DeviceWindow struct {
	ResourceType   string
	ResourceID     uint64
	StartAt, EndAt *time.Time
}

type DeviceAvailability struct {
	IncidentCount, RepeatCount, ResolvedCount uint64
	MeanResolutionSeconds                     *float64
	LastFailureAt, LastResolutionAt           *time.Time
	SampleCount, ValidSampleCount             uint64
	NoVideoCount, FrozenCount, DroppedPackets uint64
	SampledAvailabilityPercent                *float64
	QualityPartial                            bool
}
