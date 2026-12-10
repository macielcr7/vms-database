package identityprovider

import (
	"context"
	"fmt"
	"strings"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetByProviderKeyInput struct {
	ProviderKey string
}

type GetByProviderKeyUseCase struct {
	Repo portsiam.IdentityProviderRepository
}

func (uc GetByProviderKeyUseCase) Execute(ctx context.Context, in GetByProviderKeyInput) (domainiam.IdentityProvider, error) {
	if uc.Repo == nil {
		return domainiam.IdentityProvider{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.ProviderKey) == "" {
		return domainiam.IdentityProvider{}, fmt.Errorf("%w: provider_key is required", ErrInvalidInput)
	}
	return uc.Repo.GetByProviderKey(ctx, strings.TrimSpace(in.ProviderKey))
}
