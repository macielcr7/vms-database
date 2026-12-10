package role

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpdateInput struct {
	RoleID uint64
	Patch  portsiam.RoleUpdatePatch
}

type UpdateUseCase struct {
	Repo portsiam.RoleRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainiam.Role, error) {
	if uc.Repo == nil {
		return domainiam.Role{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.RoleID == 0 {
		return domainiam.Role{}, fmt.Errorf("%w: role_id is required", ErrInvalidInput)
	}

	dp := domainiam.RoleUpdatePatch{
		Name:                in.Patch.Name,
		Description:         in.Patch.Description,
		Status:              in.Patch.Status,
		DelegatedAssignable: in.Patch.DelegatedAssignable,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return domainiam.Role{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.RoleID, portsiam.RoleUpdatePatch{
		Name:                dp.Name,
		Description:         dp.Description,
		Status:              dp.Status,
		DelegatedAssignable: dp.DelegatedAssignable,
	})
}
