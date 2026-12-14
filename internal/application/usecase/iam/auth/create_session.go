package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type CreateSessionInput struct {
	UserID           uint64
	AuthGeneration   uint64
	RefreshTokenHash string
	ExpiresAt        time.Time
	IPAddress        string
	UserAgent        string
}

type CreateSessionUseCase struct {
	Sessions portsiam.SessionRepository
}

func (uc CreateSessionUseCase) Execute(ctx context.Context, in CreateSessionInput) (uint64, error) {
	if uc.Sessions == nil {
		return 0, fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if in.UserID == 0 {
		return 0, fmt.Errorf("%w: user_id is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.RefreshTokenHash) == "" {
		return 0, fmt.Errorf("%w: refresh_token_hash is required", ErrInvalidInput)
	}
	if in.ExpiresAt.IsZero() {
		return 0, fmt.Errorf("%w: expires_at is required", ErrInvalidInput)
	}
	return uc.Sessions.Create(ctx, in.UserID, in.AuthGeneration, in.RefreshTokenHash, in.ExpiresAt, in.IPAddress, in.UserAgent)
}
