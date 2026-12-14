package externalidentity

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type ListInput struct {
	Filter     portsiam.ExternalIdentityListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items       []domainiam.ExternalIdentity
	Total       uint64
	UniqueUsers uint64
}

type ListUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) (ListOutput, error) {
	if uc.Repo == nil {
		return ListOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	items, counts, err := uc.Repo.List(ctx, in.Filter, in.Pagination)
	if err != nil {
		return ListOutput{}, err
	}
	if items == nil {
		items = []domainiam.ExternalIdentity{}
	}
	return ListOutput{Items: items, Total: counts.Total, UniqueUsers: counts.UniqueUsers}, nil
}
