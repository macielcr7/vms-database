package rolepermission

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type fakeRolePermissionRepo struct{}

func (fakeRolePermissionRepo) List(ctx context.Context, filter portsiam.RolePermissionListFilter, p portscommon.Pagination) ([]domainiam.RolePermission, uint64, error) {
	return nil, 0, nil
}
func (fakeRolePermissionRepo) ListActiveKeys(context.Context, uint64, uint64, int) ([]portsiam.ActiveRolePermissionKey, error) {
	return nil, nil
}
func (fakeRolePermissionRepo) Get(ctx context.Context, rolePermissionID uint64) (domainiam.RolePermission, error) {
	return domainiam.RolePermission{}, nil
}
func (fakeRolePermissionRepo) Create(ctx context.Context, p portsiam.RolePermissionCreateParams) (domainiam.RolePermission, error) {
	return domainiam.RolePermission{}, nil
}
func (fakeRolePermissionRepo) Update(ctx context.Context, rolePermissionID uint64, patch portsiam.RolePermissionUpdatePatch) (domainiam.RolePermission, error) {
	return domainiam.RolePermission{}, nil
}
func (fakeRolePermissionRepo) Delete(ctx context.Context, rolePermissionID uint64) (bool, error) {
	return true, nil
}
