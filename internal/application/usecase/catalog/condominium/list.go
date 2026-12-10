package condominium

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type ListInput struct {
	Filter     portscatalog.CondominiumListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items []domaincatalog.Condominium
	Total uint64
}

type ListUseCase struct {
	Repo portscatalog.CondominiumRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) (ListOutput, error) {
	if uc.Repo == nil {
		return ListOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	items, total, err := uc.Repo.List(ctx, in.Filter, in.Pagination)
	if err != nil {
		return ListOutput{}, err
	}
	if items == nil {
		items = []domaincatalog.Condominium{}
	}
	return ListOutput{Items: items, Total: total}, nil
}
