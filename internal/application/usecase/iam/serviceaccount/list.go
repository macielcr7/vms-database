package serviceaccount

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type ListInput struct {
	Filter     portsiam.ServiceAccountListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items []domainiam.ServiceAccount
	Total uint64
}

type ListUseCase struct {
	Repo portsiam.ServiceAccountRepository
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
		items = []domainiam.ServiceAccount{}
	}
	return ListOutput{Items: items, Total: total}, nil
}
