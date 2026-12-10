package recording_schedule

import (
	"context"
	"fmt"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateInput struct {
	ScheduleID   uint64
	DvrID        uint64
	CameraID     uint64
	UserID       uint64
	ScheduleName string
	Enabled      bool
	StartTime    string
	EndTime      string
	DaysOfWeek   []uint32
	Status       string
}

type UpdateUseCase struct {
	Repo  portsmedia.RecordingScheduleRepository
	Clock portstime.Clock
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainmedia.RecordingSchedule, error) {
	if uc.Repo == nil {
		return domainmedia.RecordingSchedule{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ScheduleID == 0 {
		return domainmedia.RecordingSchedule{}, fmt.Errorf("%w: schedule_id is required", ErrInvalidInput)
	}

	params, err := domainmedia.NewRecordingScheduleParams(domainmedia.RecordingScheduleParams{
		DvrID:        in.DvrID,
		CameraID:     in.CameraID,
		UserID:       in.UserID,
		ScheduleName: in.ScheduleName,
		Enabled:      in.Enabled,
		StartTime:    in.StartTime,
		EndTime:      in.EndTime,
		DaysOfWeek:   in.DaysOfWeek,
		Status:       in.Status,
	})
	if err != nil {
		return domainmedia.RecordingSchedule{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	if params.Enabled && params.Status == "active" {
		nextRun, err := calculateNextRun(useClock(uc.Clock).Now(), params.StartTime, params.DaysOfWeek)
		if err != nil {
			return domainmedia.RecordingSchedule{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
		params.NextRunTime = nextRun
	}
	return uc.Repo.Update(ctx, in.ScheduleID, params)
}
