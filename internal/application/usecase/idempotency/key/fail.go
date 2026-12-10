package key

import (
	"context"
	"fmt"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
)

type FailInput struct {
	Scope        string
	Key          string
	OwnerToken   string
	ErrorMessage string
}

type FailUseCase struct {
	Repo portsid.KeyRepository
}

func (uc FailUseCase) Execute(ctx context.Context, in FailInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	p, err := domainid.NewFailParams(domainid.FailParams{
		Scope:        in.Scope,
		Key:          in.Key,
		OwnerToken:   in.OwnerToken,
		ErrorMessage: in.ErrorMessage,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Fail(ctx, p.Scope, p.Key, p.OwnerToken, p.ErrorMessage)
}
