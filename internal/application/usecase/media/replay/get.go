package replay

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type GetInput struct {
	ReplaySessionID uint64
}

type GetUseCase struct {
	Repo portsmedia.ReplaySessionRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainmedia.ReplaySession, error) {
	if uc.Repo == nil {
		return domainmedia.ReplaySession{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ReplaySessionID == 0 {
		return domainmedia.ReplaySession{}, fmt.Errorf("%w: replay_session_id is required", ErrInvalidInput)
	}

	return uc.Repo.Get(ctx, in.ReplaySessionID)
}
