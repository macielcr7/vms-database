package webhook

import (
	"context"
	"fmt"

	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type DeleteEndpointUseCase struct {
	Repo portssystem.SystemWebhookRepository
}

func (uc DeleteEndpointUseCase) Execute(ctx context.Context, endpointID uint64) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if endpointID == 0 {
		return false, fmt.Errorf("%w: endpoint_id is required", ErrInvalidInput)
	}
	return uc.Repo.DeleteWebhookEndpoint(ctx, endpointID)
}
