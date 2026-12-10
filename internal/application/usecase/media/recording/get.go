package recording

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type GetInput struct {
	RecordingID uint64
}

type GetUseCase struct {
	Repo portsmedia.RecordingRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainmedia.Recording, error) {
	if uc.Repo == nil {
		return domainmedia.Recording{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.RecordingID == 0 {
		return domainmedia.Recording{}, fmt.Errorf("%w: recording_id is required", ErrInvalidInput)
	}

	return uc.Repo.Get(ctx, in.RecordingID)
}
