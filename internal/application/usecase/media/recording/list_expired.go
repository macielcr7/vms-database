package recording

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListExpiredInput struct {
	ReferenceTime        time.Time
	DefaultRetentionDays uint32
	Statuses             []string
	ConversionStatuses   []string
	Limit                uint32
}

type ListExpiredUseCase struct {
	Repo portsmedia.RecordingRepository
}

func (uc ListExpiredUseCase) Execute(ctx context.Context, in ListExpiredInput) ([]domainmedia.Recording, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ReferenceTime.IsZero() {
		return nil, fmt.Errorf("%w: reference_time is required", ErrInvalidInput)
	}
	if in.DefaultRetentionDays == 0 {
		return nil, fmt.Errorf("%w: default_retention_days is required", ErrInvalidInput)
	}
	return uc.Repo.ListExpired(ctx, in.ReferenceTime.UTC(), in.DefaultRetentionDays, in.Statuses, in.ConversionStatuses, in.Limit)
}
