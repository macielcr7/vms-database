package webhook

import (
	"context"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type UpdateEndpointInput struct {
	EndpointID       uint64
	Params           domainsystem.WebhookEndpointParams
	ClearBearerToken bool
	ClearSecret      bool
}

type UpdateEndpointUseCase struct {
	Repo portssystem.SystemWebhookRepository
}

func (uc UpdateEndpointUseCase) Execute(ctx context.Context, in UpdateEndpointInput) (domainsystem.WebhookEndpoint, error) {
	if uc.Repo == nil {
		return domainsystem.WebhookEndpoint{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.EndpointID == 0 {
		return domainsystem.WebhookEndpoint{}, fmt.Errorf("%w: endpoint_id is required", ErrInvalidInput)
	}
	params, err := domainsystem.NewWebhookEndpointParams(in.Params)
	if err != nil {
		return domainsystem.WebhookEndpoint{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return uc.Repo.UpdateWebhookEndpoint(ctx, in.EndpointID, portssystem.UpdateWebhookEndpointParams{
		Name:                params.Name,
		Description:         params.Description,
		URL:                 params.URL,
		Status:              params.Status,
		MinSeverity:         params.MinSeverity,
		TimeoutSeconds:      params.TimeoutSeconds,
		RetryMaxAttempts:    params.RetryMaxAttempts,
		RetryBackoffSeconds: params.RetryBackoffSeconds,
		BearerToken:         params.BearerToken,
		ClearBearerToken:    in.ClearBearerToken,
		Secret:              params.Secret,
		ClearSecret:         in.ClearSecret,
	})
}
