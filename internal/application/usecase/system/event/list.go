package event

import (
	"context"
	"errors"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

var ErrInvalidInput = errors.New("invalid input")

type ListInput struct {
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

type ListUseCase struct {
	Repo portssystem.SystemEventRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) ([]domainsystem.Event, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	filter := portssystem.ListEventsFilter{
		State:        in.State,
		Resolved:     in.Resolved,
		Acknowledged: in.Acknowledged,
		Severity:     in.Severity,
		Source:       in.Source,
		EventType:    in.EventType,
		ResourceType: in.ResourceType,
		ResourceID:   in.ResourceID,
		Limit:        in.Limit,
		Offset:       in.Offset,
	}.Normalize()

	if filter.State != nil && !filter.State.IsValid() {
		return nil, fmt.Errorf("%w: state is invalid", ErrInvalidInput)
	}
	if filter.Severity != nil && !filter.Severity.IsValid() {
		return nil, fmt.Errorf("%w: severity is invalid", ErrInvalidInput)
	}
	if (filter.ResourceType == nil) != (filter.ResourceID == nil) {
		return nil, fmt.Errorf("%w: resource_type and resource_id must be set together", ErrInvalidInput)
	}
	if filter.ResourceType != nil && *filter.ResourceType == "" {
		return nil, fmt.Errorf("%w: resource_type is required", ErrInvalidInput)
	}
	if filter.Source != nil && *filter.Source == "" {
		return nil, fmt.Errorf("%w: source is required", ErrInvalidInput)
	}
	if filter.EventType != nil && *filter.EventType == "" {
		return nil, fmt.Errorf("%w: event_type is required", ErrInvalidInput)
	}
	if filter.Limit == 0 {
		filter.Limit = 100
	}

	return uc.Repo.ListEvents(ctx, filter)
}
