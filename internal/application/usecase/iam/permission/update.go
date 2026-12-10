package permission

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpdateInput struct {
	PermissionID uint64
	Patch        portsiam.PermissionUpdatePatch
}

type UpdateUseCase struct {
	Repo portsiam.PermissionRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainiam.Permission, error) {
	if uc.Repo == nil {
		return domainiam.Permission{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.PermissionID == 0 {
		return domainiam.Permission{}, fmt.Errorf("%w: permission_id is required", ErrInvalidInput)
	}

	dp := domainiam.PermissionUpdatePatch{
		Permission:  in.Patch.Permission,
		Description: in.Patch.Description,
		Status:      in.Patch.Status,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return domainiam.Permission{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.PermissionID, portsiam.PermissionUpdatePatch{
		Permission:  dp.Permission,
		Description: dp.Description,
		Status:      dp.Status,
	})
}
