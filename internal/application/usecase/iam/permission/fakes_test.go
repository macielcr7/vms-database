package permission

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type fakePermissionRepo struct{}

func (fakePermissionRepo) List(ctx context.Context, filter portsiam.PermissionListFilter, p portscommon.Pagination) ([]domainiam.Permission, uint64, error) {
	return nil, 0, nil
}
func (fakePermissionRepo) Get(ctx context.Context, permissionID uint64) (domainiam.Permission, error) {
	return domainiam.Permission{}, nil
}
func (fakePermissionRepo) Create(ctx context.Context, p portsiam.PermissionCreateParams) (domainiam.Permission, error) {
	return domainiam.Permission{}, nil
}
func (fakePermissionRepo) Update(ctx context.Context, permissionID uint64, patch portsiam.PermissionUpdatePatch) (domainiam.Permission, error) {
	return domainiam.Permission{}, nil
}
func (fakePermissionRepo) Delete(ctx context.Context, permissionID uint64) (bool, error) { return true, nil }
