package serviceaccount

import (
	"context"
	"fmt"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type DeleteInput struct {
	ServiceAccountID uint64
}

type DeleteUseCase struct {
	Repo portsiam.ServiceAccountRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ServiceAccountID == 0 {
		return false, fmt.Errorf("%w: service_account_id is required", ErrInvalidInput)
	}
	return uc.Repo.Delete(ctx, in.ServiceAccountID)
}
