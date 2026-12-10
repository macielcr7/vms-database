package externalidentity

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetByIDInput struct {
	ExternalIdentityID uint64
}

type GetByIDUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc GetByIDUseCase) Execute(ctx context.Context, in GetByIDInput) (domainiam.ExternalIdentity, error) {
	if uc.Repo == nil {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ExternalIdentityID == 0 {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: external_identity_id is required", ErrInvalidInput)
	}
	return uc.Repo.GetByID(ctx, in.ExternalIdentityID)
}
