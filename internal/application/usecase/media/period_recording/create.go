package period_recording

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	Assisted      bool
	CondominiumID uint64
	DvrID         uint64 `valid:"required"`
	CameraID      uint64 `valid:"required"`
	UserID        uint64
	StartTime     time.Time
	EndTime       time.Time
	ReleaseAt     time.Time
}

type CreateUseCase struct {
	Repo portsmedia.PeriodRecordingRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.PeriodRecording, error) {
	if uc.Repo == nil {
		return domainmedia.PeriodRecording{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	if in.Assisted {
		if in.UserID == 0 || in.StartTime.Nanosecond() != 0 || in.EndTime.Nanosecond() != 0 || in.EndTime.Sub(in.StartTime) > 24*time.Hour {
			return domainmedia.PeriodRecording{}, fmt.Errorf("%w: invalid recovery window", ErrInvalidInput)
		}
		in.ReleaseAt = in.EndTime.Add(59 * time.Second)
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
		Assisted: in.Assisted, CondominiumID: in.CondominiumID,
		DvrID:     p.DvrID,
		CameraID:  p.CameraID,
		UserID:    p.UserID,
		StartTime: p.StartTime,
		EndTime:   p.EndTime,
		ReleaseAt: p.ReleaseAt,
	})
}
