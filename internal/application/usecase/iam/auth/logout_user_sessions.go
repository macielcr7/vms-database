package auth

import (
	"context"
	"fmt"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type LogoutUserSessionsInput struct {
	UserID uint64
}

type LogoutUserSessionsUseCase struct {
	Sessions portsiam.SessionRepository
}

func (uc LogoutUserSessionsUseCase) Execute(ctx context.Context, in LogoutUserSessionsInput) (uint64, error) {
	if uc.Sessions == nil {
		return 0, fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if in.UserID == 0 {
		return 0, fmt.Errorf("%w: user_id is required", ErrInvalidInput)
	}
	return uc.Sessions.LogoutUserSessions(ctx, in.UserID)
}
