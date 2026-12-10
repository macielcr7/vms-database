package camera

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type CreateInput struct {
	DvrID uint64
	Name  string

	Channel                 int
	Description             string
	Model                   string
	StreamType              string
	Status                  string
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
}

type CreateUseCase struct {
	Repo portscatalog.CameraWriteRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domaincatalog.Camera, error) {
	if uc.Repo == nil {
		return domaincatalog.Camera{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	c, err := domaincatalog.NewCamera(domaincatalog.NewCameraParams{
		DvrID:                   in.DvrID,
		Channel:                 in.Channel,
		Name:                    in.Name,
		Description:             in.Description,
		Model:                   in.Model,
		StreamType:              in.StreamType,
		Status:                  in.Status,
		RecordingEnabled:        in.RecordingEnabled,
		StreamingEnabled:        in.StreamingEnabled,
		ContinuousStreamEnabled: in.ContinuousStreamEnabled,
	})
	if err != nil {
		return domaincatalog.Camera{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Create(ctx, portscatalog.CameraCreateParams{
		DvrID:                   c.DvrID,
		Channel:                 c.Channel,
		Name:                    c.Name,
		Description:             c.Description,
		Model:                   c.Model,
		StreamType:              c.StreamType,
		Status:                  c.Status,
		RecordingEnabled:        c.RecordingEnabled,
		StreamingEnabled:        c.StreamingEnabled,
		ContinuousStreamEnabled: c.ContinuousStreamEnabled,
	})
}
