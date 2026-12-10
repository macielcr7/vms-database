package dvr

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type countRepository interface {
	Count(ctx context.Context, filter portscatalog.DvrListFilter) (uint64, error)
}

type CountInput struct {
	Filter portscatalog.DvrListFilter
}

type CountUseCase struct {
	Repo countRepository
}

func (uc CountUseCase) Execute(ctx context.Context, in CountInput) (uint64, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if normalized := domaincatalog.NormalizeDvrManufacturer(in.Filter.Manufacturer); normalized != "" {
		if !domaincatalog.IsSupportedDvrManufacturer(normalized) {
			return 0, fmt.Errorf("%w: manufacturer must be dahua or hikvision", ErrInvalidInput)
		}
		in.Filter.Manufacturer = normalized
	}

	return uc.Repo.Count(ctx, in.Filter)
}
