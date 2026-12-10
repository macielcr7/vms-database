package iam

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type PermissionListFilter struct {
	Status string
	Query  string
}

type PermissionCreateParams struct {
	Permission  string
	Description string
	Status      string
}

type PermissionUpdatePatch struct {
	Permission  *string
	Description *string
	Status      *string
}

type PermissionRepository interface {
	List(ctx context.Context, filter PermissionListFilter, p portscommon.Pagination) ([]domainiam.Permission, uint64, error)
	Get(ctx context.Context, permissionID uint64) (domainiam.Permission, error)
	Create(ctx context.Context, p PermissionCreateParams) (domainiam.Permission, error)
	Update(ctx context.Context, permissionID uint64, patch PermissionUpdatePatch) (domainiam.Permission, error)
	Delete(ctx context.Context, permissionID uint64) (bool, error)
}
