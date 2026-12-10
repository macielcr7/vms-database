package live_stream_session

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type GetInput struct {
	SessionID uint64
}

type GetUseCase struct {
	Repo portsmedia.LiveStreamSessionRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainmedia.LiveStreamSession, error) {
	if uc.Repo == nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}

	return uc.Repo.Get(ctx, in.SessionID)
}
