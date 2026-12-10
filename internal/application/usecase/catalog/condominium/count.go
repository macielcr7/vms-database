package condominium

import (
	"context"
	"fmt"

	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type CountInput struct {
	Filter portscatalog.CondominiumListFilter
}

type CountUseCase struct {
	Repo portscatalog.CondominiumRepository
}

func (uc CountUseCase) Execute(ctx context.Context, in CountInput) (uint64, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.Count(ctx, in.Filter)
}
