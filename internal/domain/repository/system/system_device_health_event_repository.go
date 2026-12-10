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
}
