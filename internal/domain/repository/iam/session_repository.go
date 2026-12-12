package iam

import (
	"context"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
)

type SessionRepository interface {
	Create(ctx context.Context, userID uint64, refreshTokenHash string, expiresAt time.Time, ipAddress string, userAgent string) (uint64, error)
	GetByID(ctx context.Context, sessionID uint64) (domainiam.UserSession, error)
	GetByRefreshTokenHash(ctx context.Context, refreshTokenHash string) (domainiam.UserSession, error)
	RotateRefreshToken(ctx context.Context, sessionID uint64, refreshTokenHash string, expiresAt time.Time) (bool, error)
	RotateRefreshTokenIfCurrent(ctx context.Context, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error)
	LogoutSession(ctx context.Context, sessionID uint64) (bool, error)
	LogoutUserSessions(ctx context.Context, userID uint64) (uint64, error)
}
