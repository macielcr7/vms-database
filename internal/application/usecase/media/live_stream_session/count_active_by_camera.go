package live_stream_session

import (
	"context"
	"fmt"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CountActiveByCameraInput struct {
	CameraID uint64
}

type CountActiveByCameraUseCase struct {
	Repo  portsmedia.LiveStreamSessionRepository
	Clock portstime.Clock
}

func (uc CountActiveByCameraUseCase) Execute(ctx context.Context, in CountActiveByCameraInput) (uint32, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return 0, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}
	if in.CameraID == 0 {
		return 0, fmt.Errorf("%w: camera_id is required", ErrInvalidInput)
	}
	return uc.Repo.CountActiveByCamera(ctx, in.CameraID, uc.Clock.Now().UTC())
}
