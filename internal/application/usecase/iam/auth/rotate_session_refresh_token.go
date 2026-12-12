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
	if err := uc.validate(in); err != nil {
		return false, err
	}
	return uc.Sessions.RotateRefreshToken(ctx, in.SessionID, in.RefreshTokenHash, in.ExpiresAt)
}

// ExecuteIfCurrent rotates a refresh token only if the stored hash matches the expected hash.
func (uc RotateSessionRefreshTokenUseCase) ExecuteIfCurrent(ctx context.Context, in RotateSessionRefreshTokenInput, expectedHash string) (bool, error) {
	if err := uc.validate(in); err != nil {
		return false, err
	}
	expectedHash = strings.TrimSpace(expectedHash)
	if expectedHash == "" {
		return false, fmt.Errorf("%w: expected_refresh_token_hash is required", ErrInvalidInput)
	}
	return uc.Sessions.RotateRefreshTokenIfCurrent(ctx, in.SessionID, expectedHash, in.RefreshTokenHash, in.ExpiresAt)
}

func (uc RotateSessionRefreshTokenUseCase) validate(in RotateSessionRefreshTokenInput) error {
	if uc.Sessions == nil {
		return fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.RefreshTokenHash) == "" {
		return fmt.Errorf("%w: refresh_token_hash is required", ErrInvalidInput)
	}
	if in.ExpiresAt.IsZero() {
		return fmt.Errorf("%w: expires_at is required", ErrInvalidInput)
	}
	return nil
}
