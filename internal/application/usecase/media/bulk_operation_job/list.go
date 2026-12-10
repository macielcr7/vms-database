package bulk_operation_job

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListInput struct {
	Filter     portsmedia.BulkOperationJobListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items []domainmedia.BulkOperationJob
	Total uint64
}

type ListUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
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
		items = []domainmedia.BulkOperationJob{}
	}
	return ListOutput{Items: items, Total: total}, nil
}
