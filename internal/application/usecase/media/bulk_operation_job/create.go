package bulk_operation_job

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	Params portsmedia.BulkOperationJobCreateParams
}

type CreateUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.BulkOperationJob, error) {
	if uc.Repo == nil {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.Create(ctx, in.Params)
}
