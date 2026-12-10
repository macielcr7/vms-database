package replay

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListExpiredInput struct {
	CreatedBefore      time.Time
	Statuses           []string
	ConversionStatuses []string
	Limit              uint32
}

type ListExpiredUseCase struct {
	Repo portsmedia.ReplaySessionRepository
}

func (uc ListExpiredUseCase) Execute(ctx context.Context, in ListExpiredInput) ([]domainmedia.ReplaySession, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CreatedBefore.IsZero() {
		return nil, fmt.Errorf("%w: created_before is required", ErrInvalidInput)
	}
	return uc.Repo.ListExpired(ctx, in.CreatedBefore.UTC(), in.Statuses, in.ConversionStatuses, in.Limit)
}
