package identityprovider

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type ListUseCase struct {
	Repo portsiam.IdentityProviderRepository
}

func (uc ListUseCase) Execute(ctx context.Context) ([]domainiam.IdentityProvider, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.List(ctx)
}
