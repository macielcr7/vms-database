package iam

import (
	"context"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
)

type LoginLockoutPolicy struct {
	Threshold          uint32
	WindowSeconds      uint32
	BaseLockoutSeconds uint32
	MaxLockoutSeconds  uint32
}

type RegisterLoginFailureParams struct {
	UsernameOrEmailNorm string
	IPAddress           string
	Now                 time.Time
	Policy              LoginLockoutPolicy
}

type RegisterLoginFailureOutput struct {
	Lockout          domainiam.AuthLoginLockout
	LockoutTriggered bool
}

type LoginLockoutRepository interface {
	Get(ctx context.Context, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, error)
	RegisterFailure(ctx context.Context, p RegisterLoginFailureParams) (RegisterLoginFailureOutput, error)
	Clear(ctx context.Context, usernameOrEmailNorm, ipAddress string) (bool, error)
}
