package iam

import (
	"context"
	"errors"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
)

var ErrSessionAuthorizationChanged = errors.New("user authorization changed before session creation")

type SessionRepository interface {
	Create(ctx context.Context, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress string, userAgent string) (uint64, error)
	GetByID(ctx context.Context, sessionID uint64) (domainiam.UserSession, error)
	GetByRefreshTokenHash(ctx context.Context, refreshTokenHash string) (domainiam.UserSession, error)
	RotateRefreshToken(ctx context.Context, sessionID uint64, refreshTokenHash string, expiresAt time.Time) (bool, error)
	RotateRefreshTokenIfCurrent(ctx context.Context, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error)
	LogoutSession(ctx context.Context, sessionID uint64) (bool, error)
	LogoutUserSessions(ctx context.Context, userID uint64) (uint64, error)
}
