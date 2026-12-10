package auth

import (
	"errors"
	"testing"
	"time"
)

func TestNormalizeLoginLockoutScope(t *testing.T) {
	t.Parallel()

	usernameOrEmail, ipAddress, err := normalizeLoginLockoutScope(" User@Example.com ", "")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if usernameOrEmail != "user@example.com" || ipAddress != "unknown" {
		t.Fatalf("username=%q ip=%q", usernameOrEmail, ipAddress)
	}
}

func TestNormalizeLoginLockoutScope_RequiresUsername(t *testing.T) {
	t.Parallel()

	_, _, err := normalizeLoginLockoutScope("   ", "127.0.0.1")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestNormalizeLoginLockoutNow(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.FixedZone("x", -3*3600))
	got, err := normalizeLoginLockoutNow(now)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !got.Equal(now.UTC()) {
		t.Fatalf("got=%v want=%v", got, now.UTC())
	}
}
