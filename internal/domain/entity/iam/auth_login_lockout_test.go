package iam

import (
	"testing"
	"time"
)

func TestAuthLoginLockoutIsLocked(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	lockout := AuthLoginLockout{LockedUntil: now.Add(30 * time.Second)}
	if !lockout.IsLocked(now) {
		t.Fatalf("expected lockout to be active")
	}
	if lockout.IsLocked(now.Add(31 * time.Second)) {
		t.Fatalf("expected lockout to expire")
	}
}

func TestAuthLoginLockoutRetryAfter(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	lockout := AuthLoginLockout{LockedUntil: now.Add(45 * time.Second)}
	if got := lockout.RetryAfter(now); got != 45*time.Second {
		t.Fatalf("RetryAfter()=%v", got)
	}
	if got := (AuthLoginLockout{}).RetryAfter(now); got != 0 {
		t.Fatalf("RetryAfter()=%v", got)
	}
}
