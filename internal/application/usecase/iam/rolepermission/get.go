package rolepermission

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetInput struct {
	RolePermissionID uint64 `valid:"required"`
}

type GetUseCase struct {
	Repo portsiam.RolePermissionRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainiam.RolePermission, error) {
	if uc.Repo == nil {
		return domainiam.RolePermission{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.RolePermissionID == 0 {
		return domainiam.RolePermission{}, fmt.Errorf("%w: role_permission_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return domainiam.RolePermission{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Get(ctx, in.RolePermissionID)
}
