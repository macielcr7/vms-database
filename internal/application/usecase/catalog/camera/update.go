package camera

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type UpdateInput struct {
	CameraID uint64
	Patch    portscatalog.CameraUpdatePatch
}

type UpdateUseCase struct {
	Repo portscatalog.CameraWriteRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domaincatalog.Camera, error) {
	if uc.Repo == nil {
		return domaincatalog.Camera{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CameraID == 0 {
		return domaincatalog.Camera{}, fmt.Errorf("%w: camera_id is required", ErrInvalidInput)
	}

	cp := domaincatalog.CameraUpdatePatch{
		DvrID:                   in.Patch.DvrID,
		Channel:                 in.Patch.Channel,
		Name:                    in.Patch.Name,
		Description:             in.Patch.Description,
		Model:                   in.Patch.Model,
		StreamType:              in.Patch.StreamType,
		Status:                  in.Patch.Status,
		RecordingEnabled:        in.Patch.RecordingEnabled,
		StreamingEnabled:        in.Patch.StreamingEnabled,
		ContinuousStreamEnabled: in.Patch.ContinuousStreamEnabled,
	}
	cp.Normalize()
	if err := cp.Validate(); err != nil {
		return domaincatalog.Camera{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.CameraID, portscatalog.CameraUpdatePatch{
		DvrID:                   cp.DvrID,
		Channel:                 cp.Channel,
		Name:                    cp.Name,
		Description:             cp.Description,
		Model:                   cp.Model,
		StreamType:              cp.StreamType,
		Status:                  cp.Status,
		RecordingEnabled:        cp.RecordingEnabled,
		StreamingEnabled:        cp.StreamingEnabled,
		ContinuousStreamEnabled: cp.ContinuousStreamEnabled,
	})
}
