package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetLoginLockoutStateInput struct {
	UsernameOrEmail string
	IPAddress       string
	Now             time.Time
}

type GetLoginLockoutStateOutput struct {
	Lockout domainiam.AuthLoginLockout
}

type GetLoginLockoutStateUseCase struct {
	Repo portsiam.LoginLockoutRepository
}

func (uc GetLoginLockoutStateUseCase) Execute(ctx context.Context, in GetLoginLockoutStateInput) (GetLoginLockoutStateOutput, error) {
	if uc.Repo == nil {
		return GetLoginLockoutStateOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	usernameOrEmail, ipAddress, err := normalizeLoginLockoutScope(in.UsernameOrEmail, in.IPAddress)
	if err != nil {
		return GetLoginLockoutStateOutput{}, err
	}
	if _, err := normalizeLoginLockoutNow(in.Now); err != nil {
		return GetLoginLockoutStateOutput{}, err
	}

	lockout, err := uc.Repo.Get(ctx, usernameOrEmail, ipAddress)
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return GetLoginLockoutStateOutput{}, nil
		}
		return GetLoginLockoutStateOutput{}, err
	}

	return GetLoginLockoutStateOutput{Lockout: lockout}, nil
}
