package dvrenginelease

import (
	"context"
	"fmt"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

type GetInput struct {
	DvrID uint64
}

type GetUseCase struct {
	Repo portslease.DvrEngineLeaseRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainlease.DvrEngineLease, error) {
	if uc.Repo == nil {
		return domainlease.DvrEngineLease{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.DvrID == 0 {
		return domainlease.DvrEngineLease{}, fmt.Errorf("%w: dvr_id is required", ErrInvalidInput)
	}

	return uc.Repo.Get(ctx, in.DvrID)
}
