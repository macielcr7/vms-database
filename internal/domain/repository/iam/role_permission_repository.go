package iam

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type RolePermissionListFilter struct {
	RoleID       uint64
	PermissionID uint64
}

// ActiveRolePermissionKey is the permission key and cursor for a role grant.
type ActiveRolePermissionKey struct {
	PermissionID uint64
	Key          string
}

type RolePermissionCreateParams struct {
	RoleID       uint64
	PermissionID uint64
	GrantedBy    uint64
}

type RolePermissionUpdatePatch struct {
	RoleID       *uint64
	PermissionID *uint64
	GrantedBy    *uint64
}

type RolePermissionRepository interface {
	List(ctx context.Context, filter RolePermissionListFilter, p portscommon.Pagination) ([]domainiam.RolePermission, uint64, error)
	ListActiveKeys(ctx context.Context, roleID, afterPermissionID uint64, limit int) ([]ActiveRolePermissionKey, error)
	Get(ctx context.Context, rolePermissionID uint64) (domainiam.RolePermission, error)
	Create(ctx context.Context, p RolePermissionCreateParams) (domainiam.RolePermission, error)
	Update(ctx context.Context, rolePermissionID uint64, patch RolePermissionUpdatePatch) (domainiam.RolePermission, error)
	Delete(ctx context.Context, rolePermissionID uint64) (bool, error)
}
