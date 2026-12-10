package devicehealth

import (
	"context"
	"fmt"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

const (
	defaultListLimit = uint32(100)
	maxListLimit     = uint32(500)
)

var ErrInvalidInput = fmt.Errorf("invalid input")

type ListInput struct {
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

type ListUseCase struct {
	Repo portssystem.SystemDeviceHealthEventRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) ([]domainsystem.DeviceHealthEvent, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	resourceType := strings.ToLower(strings.TrimSpace(in.ResourceType))
	if resourceType == "" {
		return nil, fmt.Errorf("%w: resource_type is required", ErrInvalidInput)
	}
	if in.ResourceID == 0 {
		return nil, fmt.Errorf("%w: resource_id is required", ErrInvalidInput)
	}
	if in.Severity != nil && !in.Severity.IsValid() {
		return nil, fmt.Errorf("%w: severity is invalid", ErrInvalidInput)
	}
	if in.State != nil && !in.State.IsValid() {
		return nil, fmt.Errorf("%w: state is invalid", ErrInvalidInput)
	}
	if in.EventType != nil && !in.EventType.IsValid() {
		return nil, fmt.Errorf("%w: event_type is invalid", ErrInvalidInput)
	}

	var startAt *time.Time
	if in.StartAt != nil {
		value := in.StartAt.UTC()
		startAt = &value
	}
	var endAt *time.Time
	if in.EndAt != nil {
		value := in.EndAt.UTC()
		endAt = &value
	}
	if startAt != nil && endAt != nil && endAt.Before(*startAt) {
		return nil, fmt.Errorf("%w: end_at must be greater than or equal to start_at", ErrInvalidInput)
	}

	filter := portssystem.ListDeviceHealthEventsFilter{
		ResourceType: resourceType,
		ResourceID:   in.ResourceID,
		Severity:     in.Severity,
		State:        in.State,
		EventType:    in.EventType,
		StartAt:      startAt,
		EndAt:        endAt,
		Offset:       in.Offset,
	}
	switch {
	case in.Limit == 0:
		filter.Limit = defaultListLimit
	case in.Limit > maxListLimit:
		return nil, fmt.Errorf("%w: limit must be <= %d", ErrInvalidInput, maxListLimit)
	default:
		filter.Limit = in.Limit
	}

	return uc.Repo.ListDeviceHealthEvents(ctx, filter)
}
