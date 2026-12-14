package live_stream_session

import (
	"context"
	"fmt"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListExpiredInput struct {
	CondominiumID uint64
	Limit         uint32
}

type ListExpiredUseCase struct {
	Repo  portsmedia.LiveStreamSessionRepository
	Clock portstime.Clock
}

func (uc ListExpiredUseCase) Execute(ctx context.Context, in ListExpiredInput) ([]domainmedia.LiveStreamSession, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return nil, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}
	return uc.Repo.ListExpired(ctx, uc.Clock.Now().UTC(), in.CondominiumID, in.Limit)
}
