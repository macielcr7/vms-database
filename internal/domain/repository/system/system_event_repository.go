package system

import (
	"context"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ListEventsFilter struct {
	State        *domainsystem.EventState
	Resolved     *bool
	Acknowledged *bool
	Severity     *domainsystem.AlertSeverity
	Source       *string
	EventType    *string
	ResourceType *string
	ResourceID   *uint64
	Limit        uint32
	Offset       uint32
}

func (f ListEventsFilter) Normalize() ListEventsFilter {
	if f.Source != nil {
		value := strings.TrimSpace(*f.Source)
		f.Source = &value
	}
	if f.EventType != nil {
		value := strings.TrimSpace(*f.EventType)
		f.EventType = &value
	}
	if f.ResourceType != nil {
		value := strings.TrimSpace(*f.ResourceType)
		f.ResourceType = &value
	}
	return f
}

type AcknowledgeEventParams struct {
	AcknowledgedBy *uint64
	AcknowledgedAt time.Time
}

type ResolveEventParams struct {
	ResolvedAt time.Time
}

type SystemEventRepository interface {
	ListEvents(ctx context.Context, filter ListEventsFilter) ([]domainsystem.Event, error)
	ListEventAcknowledgements(ctx context.Context, eventID uint64) ([]domainsystem.EventAcknowledgement, error)
	AcknowledgeEvent(ctx context.Context, eventID uint64, p AcknowledgeEventParams) (domainsystem.Event, bool, error)
	ResolveEvent(ctx context.Context, eventID uint64, p ResolveEventParams) (domainsystem.Event, bool, error)
}
