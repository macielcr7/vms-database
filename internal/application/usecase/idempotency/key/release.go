package key

import (
	"context"
	"fmt"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
)

type ReleaseInput struct {
	Scope        string
	Key          string
	OwnerToken   string
	ErrorMessage string
}

type ReleaseUseCase struct {
	Repo portsid.KeyRepository
}

func (uc ReleaseUseCase) Execute(ctx context.Context, in ReleaseInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	p, err := domainid.NewReleaseParams(domainid.ReleaseParams{
		Scope:        in.Scope,
		Key:          in.Key,
		OwnerToken:   in.OwnerToken,
		ErrorMessage: in.ErrorMessage,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Release(ctx, p.Scope, p.Key, p.OwnerToken, p.ErrorMessage)
}
