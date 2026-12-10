package alert

import (
	"context"
	"fmt"
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type countRepository interface {
	Count(ctx context.Context, filter portssystem.ListAlertsFilter) (uint64, error)
}

type CountInput struct {
	Resolved     *bool
	Acknowledged *bool
	Severity     *domainsystem.AlertSeverity
	Source       *string
	AlertType    *string
	ResourceType *string
	ResourceID   *uint64
}

type CountUseCase struct {
	Repo countRepository
}

func (uc CountUseCase) Execute(ctx context.Context, in CountInput) (uint64, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	filter := portssystem.ListAlertsFilter{
		Resolved:     in.Resolved,
		Acknowledged: in.Acknowledged,
		Severity:     in.Severity,
		ResourceID:   in.ResourceID,
	}
	if in.Severity != nil && !in.Severity.IsValid() {
		return 0, fmt.Errorf("%w: severity is invalid", ErrInvalidInput)
	}
	if in.Source != nil {
		value := strings.TrimSpace(*in.Source)
		if value == "" {
			return 0, fmt.Errorf("%w: source is required when provided", ErrInvalidInput)
		}
		filter.Source = &value
	}
	if in.AlertType != nil {
		value := strings.TrimSpace(*in.AlertType)
		if value == "" {
			return 0, fmt.Errorf("%w: alert_type is required when provided", ErrInvalidInput)
		}
		filter.AlertType = &value
	}
	if in.ResourceType != nil {
		value := strings.TrimSpace(*in.ResourceType)
		if value == "" {
			return 0, fmt.Errorf("%w: resource_type is required when provided", ErrInvalidInput)
		}
		filter.ResourceType = &value
	}
	if (filter.ResourceType == nil) != (filter.ResourceID == nil) {
		return 0, fmt.Errorf("%w: resource_type and resource_id must be set together", ErrInvalidInput)
	}

	return uc.Repo.Count(ctx, filter)
}
