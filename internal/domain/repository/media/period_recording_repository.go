package media

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type PeriodRecordingCreateParams struct {
	Assisted      bool
	CondominiumID uint64
	DvrID         uint64
	CameraID      uint64
	UserID        uint64
	StartTime     time.Time
	EndTime       time.Time
	ReleaseAt     time.Time
}

type PeriodRecordingUpdateStatusPatch struct {
	Status          *string
	StatusMessage   *string
	ReplaySessionID *uint64
}

type PeriodRecordingListFilter struct {
	Window        *TimeWindow
	DvrID         uint64
	CameraID      uint64
	UserID        uint64
	CondominiumID uint64
	Status        string
	Query         string
}

type PeriodRecordingRepository interface {
	Create(ctx context.Context, p PeriodRecordingCreateParams) (domainmedia.PeriodRecording, error)
	List(ctx context.Context, filter PeriodRecordingListFilter, p portscommon.Pagination) ([]domainmedia.PeriodRecording, uint64, error)
	Get(ctx context.Context, periodRecordingID uint64) (domainmedia.PeriodRecording, error)
	UpdateStatus(ctx context.Context, periodRecordingID uint64, patch PeriodRecordingUpdateStatusPatch) (bool, error)
}
