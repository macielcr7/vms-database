package role

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type fakeRoleRepo struct{}

func (fakeRoleRepo) List(ctx context.Context, filter portsiam.RoleListFilter, p portscommon.Pagination) ([]domainiam.Role, uint64, error) {
	return nil, 0, nil
}
func (fakeRoleRepo) Get(ctx context.Context, roleID uint64) (domainiam.Role, error) { return domainiam.Role{}, nil }
func (fakeRoleRepo) Create(ctx context.Context, p portsiam.RoleCreateParams) (domainiam.Role, error) {
	return domainiam.Role{}, nil
}
func (fakeRoleRepo) Update(ctx context.Context, roleID uint64, patch portsiam.RoleUpdatePatch) (domainiam.Role, error) {
	return domainiam.Role{}, nil
}
func (fakeRoleRepo) Delete(ctx context.Context, roleID uint64) (bool, error) { return true, nil }
