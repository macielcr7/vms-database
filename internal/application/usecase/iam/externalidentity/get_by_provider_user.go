package externalidentity

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetByProviderUserInput struct {
	IdentityProviderID uint64
	UserID             uint64
}

type GetByProviderUserUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc GetByProviderUserUseCase) Execute(ctx context.Context, in GetByProviderUserInput) (domainiam.ExternalIdentity, error) {
	if uc.Repo == nil {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.IdentityProviderID == 0 || in.UserID == 0 {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: identity_provider_id and user_id are required", ErrInvalidInput)
	}
	return uc.Repo.GetByProviderAndUser(ctx, in.IdentityProviderID, in.UserID)
}
