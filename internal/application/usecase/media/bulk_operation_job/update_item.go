package bulk_operation_job

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateItemInput struct {
	JobID        uint64
	ResourceKind string
	ResourceID   uint64
	Params       portsmedia.BulkOperationJobItemUpdateParams
}

type UpdateItemUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
}

func (uc UpdateItemUseCase) Execute(ctx context.Context, in UpdateItemInput) (domainmedia.BulkOperationJobItem, error) {
	if uc.Repo == nil {
		return domainmedia.BulkOperationJobItem{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.UpdateItem(ctx, in.JobID, in.ResourceKind, in.ResourceID, in.Params)
}
