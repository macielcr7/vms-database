package permission

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetInput struct {
	PermissionID uint64 `valid:"required"`
}

type GetUseCase struct {
	Repo portsiam.PermissionRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainiam.Permission, error) {
	if uc.Repo == nil {
		return domainiam.Permission{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.PermissionID == 0 {
		return domainiam.Permission{}, fmt.Errorf("%w: permission_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return domainiam.Permission{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Get(ctx, in.PermissionID)
}
