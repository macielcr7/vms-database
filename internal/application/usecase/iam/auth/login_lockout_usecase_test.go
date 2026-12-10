package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type fakeLoginLockoutRepo struct {
	getFn             func(ctx context.Context, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, error)
	registerFailureFn func(ctx context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error)
	clearFn           func(ctx context.Context, usernameOrEmailNorm, ipAddress string) (bool, error)
}

func (f fakeLoginLockoutRepo) Get(ctx context.Context, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, error) {
	if f.getFn != nil {
		return f.getFn(ctx, usernameOrEmailNorm, ipAddress)
	}
	return domainiam.AuthLoginLockout{}, portscommon.ErrNotFound
}

func (f fakeLoginLockoutRepo) RegisterFailure(ctx context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error) {
	if f.registerFailureFn != nil {
		return f.registerFailureFn(ctx, p)
	}
	return portsiam.RegisterLoginFailureOutput{}, nil
}

func (f fakeLoginLockoutRepo) Clear(ctx context.Context, usernameOrEmailNorm, ipAddress string) (bool, error) {
	if f.clearFn != nil {
		return f.clearFn(ctx, usernameOrEmailNorm, ipAddress)
	}
	return true, nil
}

func TestGetLoginLockoutStateUseCase_Execute_notFoundReturnsZeroState(t *testing.T) {
	uc := GetLoginLockoutStateUseCase{Repo: fakeLoginLockoutRepo{}}

	out, err := uc.Execute(context.Background(), GetLoginLockoutStateInput{
		UsernameOrEmail: "User@Example.com ",
		Now:             time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("Execute err=%v", err)
	}
	if !out.Lockout.LockedUntil.IsZero() || out.Lockout.FailuresInWindow != 0 {
		t.Fatalf("expected zero lockout state, got %#v", out.Lockout)
	}
}

func TestRegisterLoginFailureUseCase_Execute_normalizesScope(t *testing.T) {
	uc := RegisterLoginFailureUseCase{
		Repo: fakeLoginLockoutRepo{
			registerFailureFn: func(_ context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error) {
				if p.UsernameOrEmailNorm != "user@example.com" {
					t.Fatalf("username=%q", p.UsernameOrEmailNorm)
				}
				if p.IPAddress != "unknown" {
					t.Fatalf("ip=%q", p.IPAddress)
				}
				return portsiam.RegisterLoginFailureOutput{}, nil
			},
		},
	}

	_, err := uc.Execute(context.Background(), RegisterLoginFailureInput{
		UsernameOrEmail:    " User@Example.com ",
		Now:                time.Now().UTC(),
		Threshold:          5,
		WindowSeconds:      300,
		BaseLockoutSeconds: 60,
		MaxLockoutSeconds:  1800,
	})
	if err != nil {
		t.Fatalf("Execute err=%v", err)
	}
}

func TestRegisterLoginFailureUseCase_Execute_validatesPolicy(t *testing.T) {
	uc := RegisterLoginFailureUseCase{Repo: fakeLoginLockoutRepo{}}

	_, err := uc.Execute(context.Background(), RegisterLoginFailureInput{
		UsernameOrEmail:    "user@example.com",
		Now:                time.Now().UTC(),
		Threshold:          0,
		WindowSeconds:      300,
		BaseLockoutSeconds: 60,
		MaxLockoutSeconds:  1800,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}
