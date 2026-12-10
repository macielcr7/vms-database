package live_stream_session

import (
	"context"
	"fmt"
	"time"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	DvrID      uint64
	CameraID   uint64
	UserID     uint64
	StreamID   string
	TTLSeconds uint32
}

type CreateUseCase struct {
	Repo  portsmedia.LiveStreamSessionRepository
	Clock portstime.Clock
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.LiveStreamSession, error) {
	if uc.Repo == nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}
	if in.TTLSeconds == 0 {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: ttl_seconds must be greater than 0", ErrInvalidInput)
	}

	expiresAt := uc.Clock.Now().UTC().Add(time.Duration(in.TTLSeconds) * time.Second)
	params, err := domainmedia.NewLiveStreamSessionCreate(domainmedia.LiveStreamSessionCreateParams{
		DvrID:     in.DvrID,
		CameraID:  in.CameraID,
		UserID:    in.UserID,
		StreamID:  in.StreamID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Create(ctx, portsmedia.LiveStreamSessionCreateParams{
		DvrID:     params.DvrID,
		CameraID:  params.CameraID,
		UserID:    params.UserID,
		StreamID:  params.StreamID,
		ExpiresAt: params.ExpiresAt,
	})
}
