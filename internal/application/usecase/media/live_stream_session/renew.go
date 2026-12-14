package live_stream_session

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type RenewInput struct {
	SessionID  uint64
	StreamID   *string
	TTLSeconds uint32
}

type RenewUseCase struct {
	Repo portsmedia.LiveStreamSessionRepository
}

func (uc RenewUseCase) Execute(ctx context.Context, in RenewInput) (domainmedia.LiveStreamSession, error) {
	if uc.Repo == nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}
	if in.TTLSeconds == 0 {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: ttl_seconds must be greater than 0", ErrInvalidInput)
	}

	params, err := domainmedia.NewLiveStreamSessionRenew(domainmedia.LiveStreamSessionRenewParams{
		StreamID:   in.StreamID,
		TTLSeconds: in.TTLSeconds,
	})
	if err != nil {
		return domainmedia.LiveStreamSession{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Renew(ctx, in.SessionID, portsmedia.LiveStreamSessionRenewParams{
		StreamID:   params.StreamID,
		TTLSeconds: params.TTLSeconds,
	})
}
