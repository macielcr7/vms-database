package dvrenginelease

import (
	"context"
	"fmt"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

type ReleaseInput struct {
	DvrID        uint64
	EngineID     string
	InstanceID   string
	FencingToken uint64
}

type ReleaseUseCase struct {
	Repo portslease.DvrEngineLeaseRepository
}

func (uc ReleaseUseCase) Execute(ctx context.Context, in ReleaseInput) (portslease.ReleaseOutput, error) {
	if uc.Repo == nil {
		return portslease.ReleaseOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	params, err := domainlease.NewReleaseParams(domainlease.ReleaseParams{
		DvrID:        in.DvrID,
		EngineID:     in.EngineID,
		InstanceID:   in.InstanceID,
		FencingToken: in.FencingToken,
	})
	if err != nil {
		return portslease.ReleaseOutput{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Release(ctx, portslease.ReleaseParams{
		DvrID:        params.DvrID,
		EngineID:     params.EngineID,
		InstanceID:   params.InstanceID,
		FencingToken: params.FencingToken,
	})
}
