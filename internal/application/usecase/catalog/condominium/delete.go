package condominium

import (
	"context"
	"fmt"
)

type deleteRepository interface {
	Delete(ctx context.Context, condominiumID uint64) (bool, error)
}

type DeleteInput struct {
	CondominiumID uint64
}

type DeleteUseCase struct {
	Repo deleteRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CondominiumID == 0 {
		return false, fmt.Errorf("%w: condominium_id is required", ErrInvalidInput)
	}
	return uc.Repo.Delete(ctx, in.CondominiumID)
}
