package auth

import (
	"context"
	"errors"
	"testing"
)

func TestClearLoginLockoutStateUseCase_RequiresRepo(t *testing.T) {
	t.Parallel()

	_, err := (ClearLoginLockoutStateUseCase{}).Execute(context.Background(), ClearLoginLockoutStateInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestClearLoginLockoutStateUseCase_NormalizesScope(t *testing.T) {
	t.Parallel()

	uc := ClearLoginLockoutStateUseCase{
		Repo: fakeLoginLockoutRepo{
			clearFn: func(_ context.Context, usernameOrEmailNorm, ipAddress string) (bool, error) {
				if usernameOrEmailNorm != "user@example.com" {
					t.Fatalf("username=%q", usernameOrEmailNorm)
				}
				if ipAddress != "unknown" {
					t.Fatalf("ip=%q", ipAddress)
				}
				return true, nil
			},
		},
	}

	cleared, err := uc.Execute(context.Background(), ClearLoginLockoutStateInput{
		UsernameOrEmail: " User@Example.com ",
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if !cleared {
		t.Fatalf("expected cleared=true")
	}
}
