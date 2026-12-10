package webhook

import (
	"context"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type CreateEndpointUseCase struct {
	Repo portssystem.SystemWebhookRepository
}

func (uc CreateEndpointUseCase) Execute(ctx context.Context, in domainsystem.WebhookEndpointParams) (domainsystem.WebhookEndpoint, error) {
	if uc.Repo == nil {
		return domainsystem.WebhookEndpoint{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	params, err := domainsystem.NewWebhookEndpointParams(in)
	if err != nil {
		return domainsystem.WebhookEndpoint{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return uc.Repo.CreateWebhookEndpoint(ctx, params)
}
