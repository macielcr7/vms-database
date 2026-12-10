package recording

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	DvrID    uint64 `valid:"required"`
	CameraID uint64 `valid:"required"`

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

type CreateUseCase struct {
	Repo portsmedia.RecordingRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.Recording, error) {
	if uc.Repo == nil {
		return domainmedia.Recording{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	start := in.StartTime
	if start.IsZero() {
		start = time.Now().UTC()
	}
	end := in.EndTime
	if end.IsZero() {
		if in.DurationSeconds > 0 {
			end = start.Add(time.Duration(in.DurationSeconds) * time.Second)
		} else {
			end = start
		}
	}

	p, err := domainmedia.NewRecordingCreate(domainmedia.RecordingCreateParams{
		DvrID:           in.DvrID,
		CameraID:        in.CameraID,
		UserID:          in.UserID,
		ScheduleID:      in.ScheduleID,
		RetentionDays:   in.RetentionDays,
		RecordingType:   in.RecordingType,
		StartTime:       start,
		EndTime:         end,
		DurationSeconds: in.DurationSeconds,
		FileName:        in.FileName,
		FilePath:        in.FilePath,
	})
	if err != nil {
		return domainmedia.Recording{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Create(ctx, portsmedia.RecordingCreateParams{
		DvrID:           p.DvrID,
		CameraID:        p.CameraID,
		UserID:          p.UserID,
		ScheduleID:      p.ScheduleID,
		RetentionDays:   p.RetentionDays,
		RecordingType:   p.RecordingType,
		StartTime:       p.StartTime,
		EndTime:         p.EndTime,
		DurationSeconds: p.DurationSeconds,
		FileName:        p.FileName,
		FilePath:        p.FilePath,
	})
}
