package recording_schedule

import (
	"context"
	"fmt"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateRunInput struct {
	ScheduleID  uint64
	LastRunTime *time.Time
	NextRunTime time.Time
}

type UpdateRunUseCase struct {
	Repo portsmedia.RecordingScheduleRepository
}

func (uc UpdateRunUseCase) Execute(ctx context.Context, in UpdateRunInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ScheduleID == 0 {
		return false, fmt.Errorf("%w: schedule_id is required", ErrInvalidInput)
	}
	if in.NextRunTime.IsZero() {
		return false, fmt.Errorf("%w: next_run_time is required", ErrInvalidInput)
	}

	var lastRunTime *time.Time
	if in.LastRunTime != nil {
		if in.LastRunTime.IsZero() {
			return false, fmt.Errorf("%w: last_run_time is invalid", ErrInvalidInput)
		}
		value := in.LastRunTime.UTC()
		lastRunTime = &value
	}

	return uc.Repo.UpdateRun(ctx, in.ScheduleID, lastRunTime, in.NextRunTime.UTC())
}
