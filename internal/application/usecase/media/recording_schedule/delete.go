package recording_schedule

import (
	"context"
	"fmt"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type DeleteInput struct {
	ScheduleID uint64
}

type DeleteUseCase struct {
	Repo portsmedia.RecordingScheduleRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ScheduleID == 0 {
		return false, fmt.Errorf("%w: schedule_id is required", ErrInvalidInput)
	}
	return uc.Repo.Delete(ctx, in.ScheduleID)
}
