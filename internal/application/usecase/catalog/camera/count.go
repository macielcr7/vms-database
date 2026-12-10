package camera

import (
	"context"
	"fmt"

	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type countRepository interface {
	Count(ctx context.Context, filter portscatalog.CameraListFilter) (uint64, error)
}

type CountInput struct {
	Filter portscatalog.CameraListFilter
}

type CountUseCase struct {
	Repo countRepository
}

func (uc CountUseCase) Execute(ctx context.Context, in CountInput) (uint64, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	return uc.Repo.Count(ctx, in.Filter)
}
