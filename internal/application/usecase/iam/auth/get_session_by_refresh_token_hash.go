package auth

import (
	"context"
	"fmt"
	"strings"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
)

type GetSessionByRefreshTokenHashInput struct {
	RefreshTokenHash string
}

type GetSessionByRefreshTokenHashUseCase struct {
	Sessions portsiam.SessionRepository
	Clock    portstime.Clock
}

func (uc GetSessionByRefreshTokenHashUseCase) Execute(ctx context.Context, in GetSessionByRefreshTokenHashInput) (domainiam.UserSession, error) {
	if uc.Sessions == nil {
		return domainiam.UserSession{}, fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return domainiam.UserSession{}, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}
	hash := strings.TrimSpace(in.RefreshTokenHash)
	if hash == "" {
		return domainiam.UserSession{}, fmt.Errorf("%w: refresh_token_hash is required", ErrInvalidInput)
	}

	sess, err := uc.Sessions.GetByRefreshTokenHash(ctx, hash)
	if err != nil {
		return domainiam.UserSession{}, err
	}

	now := uc.Clock.Now()
	if !sess.IsActive || sess.ExpiresAt.Before(now) {
		return domainiam.UserSession{}, ErrNotFound
	}

	return sess, nil
}
