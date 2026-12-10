package camera

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type DeleteInput struct {
	CameraID uint64 `valid:"required"`
}

type DeleteUseCase struct {
	Repo portscatalog.CameraWriteRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CameraID == 0 {
		return false, fmt.Errorf("%w: camera_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Delete(ctx, in.CameraID)
}
