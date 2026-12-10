package camera

import (
	"context"
	"errors"
	"fmt"

	"github.com/asaskevich/govalidator"
	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

var ErrInvalidInput = errors.New("invalid input")

type GetInput struct {
	CameraID uint64 `valid:"required"`
}

type GetUseCase struct {
	Repo portscatalog.CameraReadRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domaincatalog.Camera, error) {
	if uc.Repo == nil {
		return domaincatalog.Camera{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CameraID == 0 {
		return domaincatalog.Camera{}, fmt.Errorf("%w: camera_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return domaincatalog.Camera{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Get(ctx, in.CameraID)
}
