package recording_schedule

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListDueInput struct {
	Now   time.Time
	Limit uint32
}

type ListDueUseCase struct {
	Repo portsmedia.RecordingScheduleRepository
}

func (uc ListDueUseCase) Execute(ctx context.Context, in ListDueInput) ([]domainmedia.RecordingSchedule, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	return uc.Repo.ListDue(ctx, now.UTC(), min(in.Limit, 1000))
}
