package permission

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type DeleteInput struct {
	PermissionID uint64 `valid:"required"`
}

type DeleteUseCase struct {
	Repo portsiam.PermissionRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.PermissionID == 0 {
		return false, fmt.Errorf("%w: permission_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Delete(ctx, in.PermissionID)
}
