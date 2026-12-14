package iam

import "time"

type UserSession struct {
	ID                  uint64
	UserID              uint64
	RoleID              uint64
	CondominiumID       uint64
	RefreshTokenHash    string
	ForcePasswordChange bool
	IsActive            bool
	ExpiresAt           time.Time
}
