package auth

import (
	"fmt"
	"strings"
	"time"
)

func normalizeLoginLockoutScope(usernameOrEmail, ipAddress string) (string, string, error) {
	usernameOrEmail = strings.ToLower(strings.TrimSpace(usernameOrEmail))
	if usernameOrEmail == "" {
		return "", "", fmt.Errorf("%w: username_or_email is required", ErrInvalidInput)
	}

	ipAddress = strings.TrimSpace(ipAddress)
	if ipAddress == "" {
		ipAddress = "unknown"
	}

	return usernameOrEmail, ipAddress, nil
}

func normalizeLoginLockoutNow(now time.Time) (time.Time, error) {
	if now.IsZero() {
		return time.Time{}, fmt.Errorf("%w: now is required", ErrInvalidInput)
	}
	return now.UTC(), nil
}
