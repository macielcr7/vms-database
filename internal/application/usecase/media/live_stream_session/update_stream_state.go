package live_stream_session

import (
	"context"
	"fmt"
	"time"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateStreamStateInput struct {
	SessionID           uint64
	RequestedStreamType string
	EffectiveStreamType string
	Reason              string
	SwitchedAt          time.Time
}

type UpdateStreamStateUseCase struct {
	Repo  portsmedia.LiveStreamSessionRepository
	Clock portstime.Clock
}

func (uc UpdateStreamStateUseCase) Execute(ctx context.Context, in UpdateStreamStateInput) (domainmedia.LiveStreamSession, error) {
	if uc.Repo == nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}

	now := uc.Clock.Now().UTC()
	switchedAt := in.SwitchedAt
	if switchedAt.IsZero() {
		switchedAt = now
	} else {
		switchedAt = switchedAt.UTC()
	}
	params, err := domainmedia.NewLiveStreamSessionStreamState(domainmedia.LiveStreamSessionStreamStateParams{
		RequestedStreamType: in.RequestedStreamType,
		EffectiveStreamType: in.EffectiveStreamType,
		Reason:              in.Reason,
		SwitchedAt:          switchedAt,
	})
	if err != nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.UpdateStreamState(ctx, in.SessionID, portsmedia.LiveStreamSessionStreamStateParams{
		RequestedStreamType: params.RequestedStreamType,
		EffectiveStreamType: params.EffectiveStreamType,
		Reason:              params.Reason,
		SwitchedAt:          params.SwitchedAt,
	}, now)
}
