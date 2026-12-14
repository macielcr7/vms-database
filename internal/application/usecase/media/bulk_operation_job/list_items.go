package bulk_operation_job

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListItemsInput struct {
	JobID       uint64
	AfterItemID uint64
	Limit       uint32
}

type ListItemsOutput struct {
	Items           []domainmedia.BulkOperationJobItem
	NextAfterItemID uint64
}

type ListItemsUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
}

func (uc ListItemsUseCase) Execute(ctx context.Context, in ListItemsInput) (ListItemsOutput, error) {
	if uc.Repo == nil {
		return ListItemsOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.JobID == 0 {
		return ListItemsOutput{}, fmt.Errorf("%w: job_id is required", ErrInvalidInput)
	}
	limit := min(in.Limit, portsmedia.MaxBulkOperationJobItemPage)
	if limit == 0 {
		limit = 25
	}
	items, err := uc.Repo.ListItems(ctx, in.JobID, in.AfterItemID, limit+1)
	if err != nil {
		return ListItemsOutput{}, err
	}
	if len(items) > int(limit) {
		return ListItemsOutput{Items: items[:limit], NextAfterItemID: items[limit-1].ID}, nil
	}
	return ListItemsOutput{Items: items}, nil
}
