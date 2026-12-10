package period_recording

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type GetInput struct {
	PeriodRecordingID uint64
}

type GetUseCase struct {
	Repo portsmedia.PeriodRecordingRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainmedia.PeriodRecording, error) {
	if uc.Repo == nil {
		return domainmedia.PeriodRecording{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.PeriodRecordingID == 0 {
		return domainmedia.PeriodRecording{}, fmt.Errorf("%w: period_recording_id is required", ErrInvalidInput)
	}

	return uc.Repo.Get(ctx, in.PeriodRecordingID)
}
