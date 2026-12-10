package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

func TestRegisterLoginFailureUseCase_RequiresRepo(t *testing.T) {
	t.Parallel()

	_, err := (RegisterLoginFailureUseCase{}).Execute(context.Background(), RegisterLoginFailureInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestRegisterLoginFailureUseCase_RejectsMaxBelowBase(t *testing.T) {
	t.Parallel()

	uc := RegisterLoginFailureUseCase{Repo: fakeLoginLockoutRepo{}}
	_, err := uc.Execute(context.Background(), RegisterLoginFailureInput{
		UsernameOrEmail:    "user@example.com",
		Now:                time.Now().UTC(),
		Threshold:          5,
		WindowSeconds:      300,
		BaseLockoutSeconds: 120,
		MaxLockoutSeconds:  60,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestRegisterLoginFailureUseCase_MapsRepositoryOutput(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	uc := RegisterLoginFailureUseCase{
		Repo: fakeLoginLockoutRepo{
			registerFailureFn: func(_ context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error) {
				if p.UsernameOrEmailNorm != "user@example.com" || p.IPAddress != "127.0.0.1" {
					t.Fatalf("params=%+v", p)
				}
				return portsiam.RegisterLoginFailureOutput{
					Lockout:          domainiam.AuthLoginLockout{LockoutLevel: 2},
					LockoutTriggered: true,
				}, nil
			},
		},
	}

	out, err := uc.Execute(context.Background(), RegisterLoginFailureInput{
		UsernameOrEmail:    "User@Example.com",
		IPAddress:          "127.0.0.1",
		Now:                now,
		Threshold:          5,
		WindowSeconds:      300,
		BaseLockoutSeconds: 60,
		MaxLockoutSeconds:  1800,
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if !out.LockoutTriggered || out.Lockout.LockoutLevel != 2 {
		t.Fatalf("out=%+v", out)
	}
}
