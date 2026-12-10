package alert

import (
	"context"
	"fmt"
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

const (
	defaultListLimit = uint32(100)
	maxListLimit     = uint32(500)
)

type ListInput struct {
	Resolved     *bool
	Acknowledged *bool
	Severity     *domainsystem.AlertSeverity
	Source       *string
	AlertType    *string
	ResourceType *string
	ResourceID   *uint64
	Limit        uint32
	Offset       uint32
}

type ListUseCase struct {
	Repo portssystem.SystemAlertRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) ([]domainsystem.Alert, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	filter := portssystem.ListAlertsFilter{
		Resolved:     in.Resolved,
		Acknowledged: in.Acknowledged,
		Severity:     in.Severity,
		ResourceID:   in.ResourceID,
		Offset:       in.Offset,
	}
	if in.Severity != nil && !in.Severity.IsValid() {
		return nil, fmt.Errorf("%w: severity is invalid", ErrInvalidInput)
	}
	if in.Source != nil {
		value := strings.TrimSpace(*in.Source)
		if value == "" {
			return nil, fmt.Errorf("%w: source is required when provided", ErrInvalidInput)
		}
		filter.Source = &value
	}
	if in.AlertType != nil {
		value := strings.TrimSpace(*in.AlertType)
		if value == "" {
			return nil, fmt.Errorf("%w: alert_type is required when provided", ErrInvalidInput)
		}
		filter.AlertType = &value
	}
	if in.ResourceType != nil {
		value := strings.TrimSpace(*in.ResourceType)
		if value == "" {
			return nil, fmt.Errorf("%w: resource_type is required when provided", ErrInvalidInput)
		}
		filter.ResourceType = &value
	}
	if (filter.ResourceType == nil) != (filter.ResourceID == nil) {
		return nil, fmt.Errorf("%w: resource_type and resource_id must be set together", ErrInvalidInput)
	}
	switch {
	case in.Limit == 0:
		filter.Limit = defaultListLimit
	case in.Limit > maxListLimit:
		return nil, fmt.Errorf("%w: limit must be <= %d", ErrInvalidInput, maxListLimit)
	default:
		filter.Limit = in.Limit
	}
	return uc.Repo.List(ctx, filter)
}
