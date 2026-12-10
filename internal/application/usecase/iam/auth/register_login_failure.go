package auth

import (
	"context"
	"fmt"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type RegisterLoginFailureInput struct {
	UsernameOrEmail     string
	IPAddress           string
	Now                 time.Time
	Threshold           uint32
	WindowSeconds       uint32
	BaseLockoutSeconds  uint32
	MaxLockoutSeconds   uint32
}

type RegisterLoginFailureOutput struct {
	Lockout          domainiam.AuthLoginLockout
	LockoutTriggered bool
}

type RegisterLoginFailureUseCase struct {
	Repo portsiam.LoginLockoutRepository
}

func (uc RegisterLoginFailureUseCase) Execute(ctx context.Context, in RegisterLoginFailureInput) (RegisterLoginFailureOutput, error) {
	if uc.Repo == nil {
		return RegisterLoginFailureOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	usernameOrEmail, ipAddress, err := normalizeLoginLockoutScope(in.UsernameOrEmail, in.IPAddress)
	if err != nil {
		return RegisterLoginFailureOutput{}, err
	}
	now, err := normalizeLoginLockoutNow(in.Now)
	if err != nil {
		return RegisterLoginFailureOutput{}, err
	}
	if in.Threshold == 0 {
		return RegisterLoginFailureOutput{}, fmt.Errorf("%w: threshold is required", ErrInvalidInput)
	}
	if in.WindowSeconds == 0 {
		return RegisterLoginFailureOutput{}, fmt.Errorf("%w: window_seconds is required", ErrInvalidInput)
	}
	if in.BaseLockoutSeconds == 0 {
		return RegisterLoginFailureOutput{}, fmt.Errorf("%w: base_lockout_seconds is required", ErrInvalidInput)
	}
	if in.MaxLockoutSeconds == 0 {
		return RegisterLoginFailureOutput{}, fmt.Errorf("%w: max_lockout_seconds is required", ErrInvalidInput)
	}
	if in.MaxLockoutSeconds < in.BaseLockoutSeconds {
		return RegisterLoginFailureOutput{}, fmt.Errorf("%w: max_lockout_seconds must be >= base_lockout_seconds", ErrInvalidInput)
	}

	out, err := uc.Repo.RegisterFailure(ctx, portsiam.RegisterLoginFailureParams{
		UsernameOrEmailNorm: usernameOrEmail,
		IPAddress:           ipAddress,
		Now:                 now,
		Policy: portsiam.LoginLockoutPolicy{
			Threshold:          in.Threshold,
			WindowSeconds:      in.WindowSeconds,
			BaseLockoutSeconds: in.BaseLockoutSeconds,
			MaxLockoutSeconds:  in.MaxLockoutSeconds,
		},
	})
	if err != nil {
		return RegisterLoginFailureOutput{}, err
	}

	return RegisterLoginFailureOutput{
		Lockout:          out.Lockout,
		LockoutTriggered: out.LockoutTriggered,
	}, nil
}
