package event

import (
	"context"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type ListAcknowledgementsInput struct {
	EventID uint64
}

type ListAcknowledgementsUseCase struct {
	Repo portssystem.SystemEventRepository
}

func (uc ListAcknowledgementsUseCase) Execute(ctx context.Context, in ListAcknowledgementsInput) ([]domainsystem.EventAcknowledgement, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.EventID == 0 {
		return nil, fmt.Errorf("%w: event_id is required", ErrInvalidInput)
	}

	return uc.Repo.ListEventAcknowledgements(ctx, in.EventID)
}
