package bulk_operation_job

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type GetInput struct {
	ID           uint64
	InlineBudget *portsmedia.BulkOperationJobInlineBudget
}

type GetUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainmedia.BulkOperationJob, error) {
	if uc.Repo == nil {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.Get(ctx, in.ID, in.InlineBudget)
}
