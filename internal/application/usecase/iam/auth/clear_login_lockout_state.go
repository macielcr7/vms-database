package auth

import (
	"context"
	"fmt"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type ClearLoginLockoutStateInput struct {
	UsernameOrEmail string
	IPAddress       string
}

type ClearLoginLockoutStateUseCase struct {
	Repo portsiam.LoginLockoutRepository
}

func (uc ClearLoginLockoutStateUseCase) Execute(ctx context.Context, in ClearLoginLockoutStateInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	usernameOrEmail, ipAddress, err := normalizeLoginLockoutScope(in.UsernameOrEmail, in.IPAddress)
	if err != nil {
		return false, err
	}

	return uc.Repo.Clear(ctx, usernameOrEmail, ipAddress)
}
