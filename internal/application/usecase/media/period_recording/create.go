package period_recording

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	DvrID     uint64 `valid:"required"`
	CameraID  uint64 `valid:"required"`
	UserID    uint64
	StartTime time.Time
	EndTime   time.Time
	ReleaseAt time.Time
}

type CreateUseCase struct {
	Repo portsmedia.PeriodRecordingRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.PeriodRecording, error) {
	if uc.Repo == nil {
		return domainmedia.PeriodRecording{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	p, err := domainmedia.NewPeriodRecordingCreate(domainmedia.PeriodRecordingCreateParams{
		DvrID:     in.DvrID,
		CameraID:  in.CameraID,
		UserID:    in.UserID,
		StartTime: in.StartTime,
		EndTime:   in.EndTime,
		ReleaseAt: in.ReleaseAt,
	})
	if err != nil {
		return domainmedia.PeriodRecording{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Create(ctx, portsmedia.PeriodRecordingCreateParams{
		DvrID:     p.DvrID,
		CameraID:  p.CameraID,
		UserID:    p.UserID,
		StartTime: p.StartTime,
		EndTime:   p.EndTime,
		ReleaseAt: p.ReleaseAt,
	})
}
