package iam

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type UserListFilter struct {
	RoleID                  uint64
	CondominiumID           uint64
	Status                  string
	Query                   string
	DelegatedAssignableOnly bool
}

type UserCreateParams struct {
	Username            string
	Email               string
	PasswordHash        string
	FullName            string
	RoleID              uint64
	CondominiumID       uint64
	Department          string
	Phone               string
	AvatarURL           string
	Status              string
	ForcePasswordChange bool
}

type UserUpdatePatch struct {
	Username            *string
	Email               *string
	PasswordHash        *string
	PasswordSessionID   uint64
	InvalidateSessions  bool
	FullName            *string
	RoleID              *uint64
	CondominiumID       *uint64
	Department          *string
	Phone               *string
	AvatarURL           *string
	Status              *string
	ForcePasswordChange *bool
}

type UserRepository interface {
	List(ctx context.Context, filter UserListFilter, p portscommon.Pagination) ([]domainiam.User, uint64, error)
	Get(ctx context.Context, userID uint64) (domainiam.User, error)
	Create(ctx context.Context, p UserCreateParams) (domainiam.User, error)
	Update(ctx context.Context, userID uint64, patch UserUpdatePatch) (domainiam.User, error)
	Delete(ctx context.Context, userID uint64) (bool, error)

	GetAuthByUsernameOrEmail(ctx context.Context, usernameOrEmail string) (domainiam.UserAuth, error)
	GetPasswordHashForSession(ctx context.Context, userID, sessionID uint64) (string, error)
	TouchLastLogin(ctx context.Context, userID uint64) error
}
