package period_recording

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateStatusInput struct {
	PeriodRecordingID uint64
	Patch             portsmedia.PeriodRecordingUpdateStatusPatch
}

type UpdateStatusUseCase struct {
	Repo portsmedia.PeriodRecordingRepository
}

func (uc UpdateStatusUseCase) Execute(ctx context.Context, in UpdateStatusInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.PeriodRecordingID == 0 {
		return false, fmt.Errorf("%w: period_recording_id is required", ErrInvalidInput)
	}

	dp := domainmedia.PeriodRecordingUpdateStatusPatch{
		Status:          in.Patch.Status,
		StatusMessage:   in.Patch.StatusMessage,
		ReplaySessionID: in.Patch.ReplaySessionID,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.UpdateStatus(ctx, in.PeriodRecordingID, portsmedia.PeriodRecordingUpdateStatusPatch{
		Status:          dp.Status,
		StatusMessage:   dp.StatusMessage,
		ReplaySessionID: dp.ReplaySessionID,
	})
}
