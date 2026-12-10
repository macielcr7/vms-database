package auth

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
)

type GetSessionByIDInput struct {
	SessionID uint64
}

type GetSessionByIDUseCase struct {
	Sessions portsiam.SessionRepository
	Clock    portstime.Clock
}

func (uc GetSessionByIDUseCase) Execute(ctx context.Context, in GetSessionByIDInput) (domainiam.UserSession, error) {
	if uc.Sessions == nil {
		return domainiam.UserSession{}, fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return domainiam.UserSession{}, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return domainiam.UserSession{}, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}

	sess, err := uc.Sessions.GetByID(ctx, in.SessionID)
	if err != nil {
		return domainiam.UserSession{}, err
	}

	now := uc.Clock.Now()
	if !sess.IsActive || sess.ExpiresAt.Before(now) {
		return domainiam.UserSession{}, ErrNotFound
	}

	return sess, nil
}
