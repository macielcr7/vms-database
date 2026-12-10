package rolepermission

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type CreateInput struct {
	RoleID       uint64
	PermissionID uint64

	GrantedBy uint64
}

type CreateUseCase struct {
	Repo portsiam.RolePermissionRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainiam.RolePermission, error) {
	if uc.Repo == nil {
		return domainiam.RolePermission{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	rp, err := domainiam.NewRolePermission(domainiam.NewRolePermissionParams{
		RoleID:       in.RoleID,
		PermissionID: in.PermissionID,
		GrantedBy:    in.GrantedBy,
	})
	if err != nil {
		return domainiam.RolePermission{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Create(ctx, portsiam.RolePermissionCreateParams{
		RoleID:       rp.RoleID,
		PermissionID: rp.PermissionID,
		GrantedBy:    rp.GrantedBy,
	})
}
