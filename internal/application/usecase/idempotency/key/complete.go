package key

import (
	"context"
	"fmt"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
)

type CompleteInput struct {
	Scope          string
	Key            string
	OwnerToken     string
	ResponseJSON   any
	OutcomeUnknown bool
}

type CompleteUseCase struct {
	Repo portsid.KeyRepository
}

func (uc CompleteUseCase) Execute(ctx context.Context, in CompleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	p, err := domainid.NewCompleteParams(domainid.CompleteParams{
		Scope:        in.Scope,
		Key:          in.Key,
		OwnerToken:   in.OwnerToken,
		ResponseJSON: in.ResponseJSON,
	})
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Complete(ctx, p.Scope, p.Key, p.OwnerToken, p.ResponseJSON, in.OutcomeUnknown)
}
