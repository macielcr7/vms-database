package webhook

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

type ListDeliveriesInput struct {
	EndpointID   *uint64
	Status       *domainsystem.WebhookDeliveryStatus
	WebhookEvent *string
	Limit        uint32
	Offset       uint32
}

type ListDeliveriesUseCase struct {
	Repo portssystem.SystemWebhookRepository
}

func (uc ListDeliveriesUseCase) Execute(ctx context.Context, in ListDeliveriesInput) ([]domainsystem.WebhookDelivery, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.EndpointID != nil && *in.EndpointID == 0 {
		return nil, fmt.Errorf("%w: endpoint_id must be > 0", ErrInvalidInput)
	}
	if in.Status != nil && !in.Status.IsValid() {
		return nil, fmt.Errorf("%w: status is invalid", ErrInvalidInput)
	}
	var webhookEvent *string
	if in.WebhookEvent != nil {
		value := strings.TrimSpace(*in.WebhookEvent)
		if value == "" {
			return nil, fmt.Errorf("%w: webhook_event is required", ErrInvalidInput)
		}
		webhookEvent = &value
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = defaultListLimit
	case limit > maxListLimit:
		return nil, fmt.Errorf("%w: limit must be <= %d", ErrInvalidInput, maxListLimit)
	}

	return uc.Repo.ListWebhookDeliveries(ctx, portssystem.ListWebhookDeliveriesFilter{
		EndpointID:   in.EndpointID,
		Status:       in.Status,
		WebhookEvent: webhookEvent,
		Limit:        limit,
		Offset:       in.Offset,
	})
}
