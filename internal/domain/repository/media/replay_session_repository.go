package media

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type ReplaySessionCreateParams struct {
	DvrID     uint64
	CameraID  uint64
	UserID    uint64
	StartTime time.Time
	EndTime   time.Time
	FileName  string
	FilePath  string
}

type ReplaySessionUpdatePatch struct {
	FileSize                     *uint64
	SourceFrameRate              *string
	Status                       *string
	ConversionStatus             *string
	ExpectedConversionStatus     *string
	ExpectedConversionGeneration *uint64
	Mp4FileName                  *string
	Mp4FilePath                  *string
	Mp4FileSize                  *uint64
	Mp4DurationSeconds           *float32
	ConversionStartedAt          *time.Time
	ExpectedConversionStartedAt  *time.Time
	ConversionCompletedAt        *time.Time
	ConversionError              *string
	OriginalDeleted              *bool
}

type ReplaySessionListFilter struct {
	DvrID         uint64
	CameraID      uint64
	CondominiumID uint64
	Status        string
	Query         string
}

type ReplaySessionRepository interface {
	Create(ctx context.Context, p ReplaySessionCreateParams) (domainmedia.ReplaySession, error)
	List(ctx context.Context, filter ReplaySessionListFilter, p portscommon.Pagination) ([]domainmedia.ReplaySession, uint64, error)
	Get(ctx context.Context, replayID uint64) (domainmedia.ReplaySession, error)
	Update(ctx context.Context, replayID uint64, patch ReplaySessionUpdatePatch) (bool, error)
	ListPendingConversion(ctx context.Context, conversionStatuses []string, limit uint32) ([]domainmedia.ReplaySession, error)
	ListExpired(ctx context.Context, createdBefore time.Time, statuses []string, conversionStatuses []string, limit uint32) ([]domainmedia.ReplaySession, error)
	Delete(ctx context.Context, replayID uint64) (bool, error)
}
