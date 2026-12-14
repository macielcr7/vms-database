package externalidentity

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type RebindInput struct {
	ExternalIdentityID uint64
	UserID             uint64
	ExpectedUserID     uint64
}

type RebindUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc RebindUseCase) Execute(ctx context.Context, in RebindInput) (domainiam.ExternalIdentity, error) {
	if uc.Repo == nil {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ExternalIdentityID == 0 || in.UserID == 0 {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: external_identity_id and user_id are required", ErrInvalidInput)
	}
	return uc.Repo.Rebind(ctx, in.ExternalIdentityID, in.UserID, in.ExpectedUserID)
}
