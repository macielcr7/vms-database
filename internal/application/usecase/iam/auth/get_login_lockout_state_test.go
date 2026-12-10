package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
)

func TestGetLoginLockoutStateUseCase_RequiresRepo(t *testing.T) {
	t.Parallel()

	_, err := (GetLoginLockoutStateUseCase{}).Execute(context.Background(), GetLoginLockoutStateInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetLoginLockoutStateUseCase_RequiresNow(t *testing.T) {
	t.Parallel()

	uc := GetLoginLockoutStateUseCase{Repo: fakeLoginLockoutRepo{}}

	_, err := uc.Execute(context.Background(), GetLoginLockoutStateInput{
		UsernameOrEmail: "user@example.com",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetLoginLockoutStateUseCase_NormalizesScopeAndReturnsLockout(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	uc := GetLoginLockoutStateUseCase{
		Repo: fakeLoginLockoutRepo{
			getFn: func(_ context.Context, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, error) {
				if usernameOrEmailNorm != "user@example.com" {
					t.Fatalf("username=%q", usernameOrEmailNorm)
				}
				if ipAddress != "unknown" {
					t.Fatalf("ip=%q", ipAddress)
				}
				return domainiam.AuthLoginLockout{UsernameOrEmailNorm: usernameOrEmailNorm, IPAddress: ipAddress}, nil
			},
		},
	}

	out, err := uc.Execute(context.Background(), GetLoginLockoutStateInput{
		UsernameOrEmail: " User@Example.com ",
		Now:             now,
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if out.Lockout.UsernameOrEmailNorm != "user@example.com" || out.Lockout.IPAddress != "unknown" {
		t.Fatalf("lockout=%+v", out.Lockout)
	}
}
