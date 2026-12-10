package key

import (
	"context"
	"fmt"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
)

type AcquireInput struct {
	Scope       string
	Key         string
	RequestHash string
	OwnerToken  string
	TTLSeconds  uint32
}

type AcquireUseCase struct {
	Repo portsid.KeyRepository
}

func (uc AcquireUseCase) Execute(ctx context.Context, in AcquireInput) (portsid.AcquireOutput, error) {
	if uc.Repo == nil {
		return portsid.AcquireOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	p, err := domainid.NewAcquireParams(domainid.AcquireParams{
		Scope:       in.Scope,
		Key:         in.Key,
		RequestHash: in.RequestHash,
		OwnerToken:  in.OwnerToken,
		TTLSeconds:  in.TTLSeconds,
	})
	if err != nil {
		return portsid.AcquireOutput{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Acquire(ctx, p.Scope, p.Key, p.RequestHash, p.OwnerToken, p.TTLSeconds)
}
