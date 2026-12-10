package live_stream_session

import (
	"context"
	"fmt"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type DeleteInput struct {
	SessionID uint64
}

type DeleteUseCase struct {
	Repo portsmedia.LiveStreamSessionRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (portsmedia.DeleteLiveStreamSessionOutput, error) {
	if uc.Repo == nil {
		return portsmedia.DeleteLiveStreamSessionOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return portsmedia.DeleteLiveStreamSessionOutput{}, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}
	return uc.Repo.Delete(ctx, in.SessionID)
}
