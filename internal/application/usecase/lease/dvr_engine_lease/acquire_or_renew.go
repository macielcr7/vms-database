package dvrenginelease

import (
	"context"
	"fmt"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

type AcquireOrRenewInput struct {
	DvrID                uint64
	EngineID             string
	InstanceID           string
	OwnerAddr            string
	TTLSeconds           uint32
	ExpectedFencingToken *uint64
}

type AcquireOrRenewUseCase struct {
	Repo portslease.DvrEngineLeaseRepository
}

func (uc AcquireOrRenewUseCase) Execute(ctx context.Context, in AcquireOrRenewInput) (portslease.AcquireOrRenewOutput, error) {
	if uc.Repo == nil {
		return portslease.AcquireOrRenewOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	params, err := domainlease.NewAcquireOrRenewParams(domainlease.AcquireOrRenewParams{
		DvrID:                in.DvrID,
		EngineID:             in.EngineID,
		InstanceID:           in.InstanceID,
		OwnerAddr:            in.OwnerAddr,
		TTLSeconds:           in.TTLSeconds,
		ExpectedFencingToken: in.ExpectedFencingToken,
	})
	if err != nil {
		return portslease.AcquireOrRenewOutput{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.AcquireOrRenew(ctx, portslease.AcquireOrRenewParams{
		DvrID:                params.DvrID,
		EngineID:             params.EngineID,
		InstanceID:           params.InstanceID,
		OwnerAddr:            params.OwnerAddr,
		TTLSeconds:           params.TTLSeconds,
		ExpectedFencingToken: params.ExpectedFencingToken,
	})
}
