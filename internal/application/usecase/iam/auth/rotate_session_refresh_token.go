package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type RotateSessionRefreshTokenInput struct {
	SessionID        uint64
	RefreshTokenHash string
	ExpiresAt        time.Time
}

type RotateSessionRefreshTokenUseCase struct {
	Sessions portsiam.SessionRepository
}

func (uc RotateSessionRefreshTokenUseCase) Execute(ctx context.Context, in RotateSessionRefreshTokenInput) (bool, error) {
	if uc.Sessions == nil {
		return false, fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return false, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.RefreshTokenHash) == "" {
		return false, fmt.Errorf("%w: refresh_token_hash is required", ErrInvalidInput)
	}
	if in.ExpiresAt.IsZero() {
		return false, fmt.Errorf("%w: expires_at is required", ErrInvalidInput)
	}
	return uc.Sessions.RotateRefreshToken(ctx, in.SessionID, in.RefreshTokenHash, in.ExpiresAt)
}
