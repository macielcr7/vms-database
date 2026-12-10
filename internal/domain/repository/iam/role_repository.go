package iam

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type RoleListFilter struct {
	Status                   string
	Query                    string
	DelegatedAssignableOnly  bool
}

type RoleCreateParams struct {
	Name                string
	Description         string
	Status              string
	DelegatedAssignable bool
}

type RoleUpdatePatch struct {
	Name                *string
	Description         *string
	Status              *string
	DelegatedAssignable *bool
}

type RoleRepository interface {
	List(ctx context.Context, filter RoleListFilter, p portscommon.Pagination) ([]domainiam.Role, uint64, error)
	Get(ctx context.Context, roleID uint64) (domainiam.Role, error)
	Create(ctx context.Context, p RoleCreateParams) (domainiam.Role, error)
	Update(ctx context.Context, roleID uint64, patch RoleUpdatePatch) (domainiam.Role, error)
	Delete(ctx context.Context, roleID uint64) (bool, error)
}
