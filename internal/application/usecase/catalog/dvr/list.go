package dvr

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type ListInput struct {
	Filter     portscatalog.DvrListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items []domaincatalog.Dvr
	Total uint64
}

type ListUseCase struct {
	Repo portscatalog.DvrReadRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) (ListOutput, error) {
	if uc.Repo == nil {
		return ListOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if normalized := domaincatalog.NormalizeDvrManufacturer(in.Filter.Manufacturer); normalized != "" {
		if !domaincatalog.IsSupportedDvrManufacturer(normalized) {
			return ListOutput{}, fmt.Errorf("%w: manufacturer must be dahua or hikvision", ErrInvalidInput)
		}
		in.Filter.Manufacturer = normalized
	}

	items, total, err := uc.Repo.List(ctx, in.Filter, in.Pagination)
	if err != nil {
		return ListOutput{}, err
	}
	if items == nil {
		items = []domaincatalog.Dvr{}
	}
	return ListOutput{Items: items, Total: total}, nil
}
