package rolepermission

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpdateInput struct {
	RolePermissionID uint64
	Patch            portsiam.RolePermissionUpdatePatch
}

type UpdateUseCase struct {
	Repo portsiam.RolePermissionRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainiam.RolePermission, error) {
	if uc.Repo == nil {
		return domainiam.RolePermission{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.RolePermissionID == 0 {
		return domainiam.RolePermission{}, fmt.Errorf("%w: role_permission_id is required", ErrInvalidInput)
	}

	dp := domainiam.RolePermissionUpdatePatch{
		RoleID:       in.Patch.RoleID,
		PermissionID: in.Patch.PermissionID,
		GrantedBy:    in.Patch.GrantedBy,
	}
	if err := dp.Validate(); err != nil {
		return domainiam.RolePermission{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.RolePermissionID, portsiam.RolePermissionUpdatePatch{
		RoleID:       dp.RoleID,
		PermissionID: dp.PermissionID,
		GrantedBy:    dp.GrantedBy,
	})
}
