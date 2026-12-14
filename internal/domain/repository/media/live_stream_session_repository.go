package media

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type LiveStreamSessionCreateParams struct {
	DvrID     uint64
	CameraID  uint64
	UserID    uint64
	StreamID  string
	ExpiresAt time.Time
}

type LiveStreamSessionRenewParams struct {
	StreamID   *string
	TTLSeconds uint32
}

type LiveStreamSessionStreamStateParams struct {
	RequestedStreamType string
	EffectiveStreamType string
	Reason              string
	SwitchedAt          time.Time
}

type DeleteLiveStreamSessionOutput struct {
	Deleted bool
	Session domainmedia.LiveStreamSession
}

type LiveStreamSessionListFilter struct {
	DvrID         uint64
	CameraID      uint64
	CondominiumID uint64
	OnlyActive    bool
}

// MaxExpiredLiveStreamSessions is the largest live cleanup page.
const MaxExpiredLiveStreamSessions uint32 = 500

type LiveStreamSessionRepository interface {
	Create(ctx context.Context, p LiveStreamSessionCreateParams) (domainmedia.LiveStreamSession, error)
	List(ctx context.Context, filter LiveStreamSessionListFilter, p portscommon.Pagination, now time.Time) ([]domainmedia.LiveStreamSession, uint64, error)
	Get(ctx context.Context, sessionID uint64) (domainmedia.LiveStreamSession, error)
	Renew(ctx context.Context, sessionID uint64, p LiveStreamSessionRenewParams) (domainmedia.LiveStreamSession, error)
	UpdateStreamState(ctx context.Context, sessionID uint64, p LiveStreamSessionStreamStateParams) (domainmedia.LiveStreamSession, error)
	Delete(ctx context.Context, sessionID uint64) (DeleteLiveStreamSessionOutput, error)
	CountActiveByCamera(ctx context.Context, cameraID uint64, now time.Time) (uint32, error)
	ListExpired(ctx context.Context, now time.Time, condominiumID uint64, limit uint32) ([]domainmedia.LiveStreamSession, error)
}
