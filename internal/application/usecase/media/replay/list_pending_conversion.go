package replay

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListPendingConversionInput struct {
	ConversionStatuses []string
	Limit              uint32
}

type ListPendingConversionUseCase struct {
	Repo portsmedia.ReplaySessionRepository
}

func (uc ListPendingConversionUseCase) Execute(ctx context.Context, in ListPendingConversionInput) ([]domainmedia.ReplaySession, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	return uc.Repo.ListPendingConversion(ctx, in.ConversionStatuses, in.Limit)
}
