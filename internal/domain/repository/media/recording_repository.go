package media

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type RecordingCreateParams struct {
	DvrID           uint64
	CameraID        uint64
	UserID          uint64
	ScheduleID      uint64
	RetentionDays   uint32
	RecordingType   string
	StartTime       time.Time
	EndTime         time.Time
	DurationSeconds uint32
	FileName        string
	FilePath        string
}

type RecordingUpdatePatch struct {
	CapturedDurationMS           *uint64
	FileSize                     *uint64
	SourceFrameRate              *string
	DurationSeconds              *uint32
	Status                       *string
	StatusMessage                *string
	ReplacementRecordingID       *uint64
	RootRecordingID              *uint64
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

type RecordingListFilter struct {
	Window        *TimeWindow
	DvrID         uint64
	CameraID      uint64
	CondominiumID uint64
	Status        string
	Query         string
}

// RecordingContinuation is the persisted successor and the caller's start authorization.
type RecordingContinuation struct {
	Recording        domainmedia.Recording
	Claimed          bool
	RemainingSeconds uint32
	Message          string
}

// RecordingContinuationUpdate carries the Engine's start identity and capture status.
type RecordingContinuationUpdate struct {
	CapturedDurationMS *uint64
	Generation         uint64
	StartToken         string
	Status             string
	Message            string
	SourceFrameRate    string
}

type RecordingContinuationResult struct {
	Accepted bool
	Changed  bool
}

type RecordingRepository interface {
	Create(ctx context.Context, p RecordingCreateParams) (domainmedia.Recording, error)
	ReserveContinuation(ctx context.Context, recordingID uint64, minSeconds uint32) (RecordingContinuation, error)
	UpdateContinuation(ctx context.Context, recordingID uint64, p RecordingContinuationUpdate) (RecordingContinuationResult, error)
	List(ctx context.Context, filter RecordingListFilter, p portscommon.Pagination) ([]domainmedia.Recording, uint64, error)
	Get(ctx context.Context, recordingID uint64) (domainmedia.Recording, error)
	Update(ctx context.Context, recordingID uint64, patch RecordingUpdatePatch) (bool, error)
	ListPendingConversion(ctx context.Context, conversionStatuses []string, limit uint32) ([]domainmedia.Recording, error)
	ListExpired(ctx context.Context, referenceTime time.Time, defaultRetentionDays uint32, statuses []string, conversionStatuses []string, limit uint32) ([]domainmedia.Recording, error)
	Delete(ctx context.Context, recordingID uint64) (bool, error)
}
