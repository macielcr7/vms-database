package webhook

import (
	"context"
	"errors"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

var ErrInvalidInput = errors.New("invalid input")

type ListEndpointsInput struct {
	Status *domainsystem.WebhookEndpointStatus
}

type ListEndpointsUseCase struct {
	Repo portssystem.SystemWebhookRepository
}

func (uc ListEndpointsUseCase) Execute(ctx context.Context, in ListEndpointsInput) ([]domainsystem.WebhookEndpoint, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.Status != nil && !in.Status.IsValid() {
		return nil, fmt.Errorf("%w: status is invalid", ErrInvalidInput)
	}
	return uc.Repo.ListWebhookEndpoints(ctx, portssystem.ListWebhookEndpointsFilter{Status: in.Status})
}
