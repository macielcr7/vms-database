package serviceaccount

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetInput struct {
	ServiceAccountID uint64
}

type GetUseCase struct {
	Repo portsiam.ServiceAccountRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainiam.ServiceAccount, error) {
	if uc.Repo == nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ServiceAccountID == 0 {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: service_account_id is required", ErrInvalidInput)
	}
	return uc.Repo.Get(ctx, in.ServiceAccountID)
}
