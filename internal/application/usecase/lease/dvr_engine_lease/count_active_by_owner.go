package dvrenginelease

import (
	"context"
	"fmt"

	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

type CountActiveByOwnerUseCase struct {
	Repo portslease.DvrEngineLeaseRepository
}

func (uc CountActiveByOwnerUseCase) Execute(ctx context.Context) ([]portslease.OwnerCount, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.CountActiveByOwner(ctx)
}
