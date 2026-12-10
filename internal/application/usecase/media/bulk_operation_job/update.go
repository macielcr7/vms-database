package bulk_operation_job

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateInput struct {
	ID     uint64
	Params portsmedia.BulkOperationJobUpdateParams
}

type UpdateUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainmedia.BulkOperationJob, error) {
	if uc.Repo == nil {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.Update(ctx, in.ID, in.Params)
}
