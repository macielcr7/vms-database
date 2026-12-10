package iam

import "time"

type AuthLoginLockout struct {
	UsernameOrEmailNorm string
	IPAddress           string
	FailuresInWindow    uint32
	LockoutLevel        uint32
	WindowStartedAt     time.Time
	LastFailedAt        time.Time
	LockedUntil         time.Time
}

func (l AuthLoginLockout) IsLocked(now time.Time) bool {
	if l.LockedUntil.IsZero() {
		return false
	}
	return l.LockedUntil.After(now.UTC())
}

func (l AuthLoginLockout) RetryAfter(now time.Time) time.Duration {
	if !l.IsLocked(now) {
		return 0
	}
	return l.LockedUntil.Sub(now.UTC())
}
