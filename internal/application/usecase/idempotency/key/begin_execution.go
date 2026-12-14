package key

import (
	"context"
	"fmt"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
)

type BeginExecutionUseCase struct {
	Repo portsid.KeyRepository
}

func (uc BeginExecutionUseCase) Execute(ctx context.Context, scope, key, ownerToken string) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	params, err := domainid.NewAcquireParams(domainid.AcquireParams{
		Scope:      scope,
		Key:        key,
		OwnerToken: ownerToken,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.BeginExecution(ctx, params.Scope, params.Key, params.OwnerToken)
}
