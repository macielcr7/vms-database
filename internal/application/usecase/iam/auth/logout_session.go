package auth

import (
	"context"
	"fmt"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type LogoutSessionInput struct {
	SessionID uint64
}

type LogoutSessionUseCase struct {
	Sessions portsiam.SessionRepository
}

func (uc LogoutSessionUseCase) Execute(ctx context.Context, in LogoutSessionInput) (bool, error) {
	if uc.Sessions == nil {
		return false, fmt.Errorf("%w: sessions repo is required", ErrInvalidInput)
	}
	if in.SessionID == 0 {
		return false, fmt.Errorf("%w: session_id is required", ErrInvalidInput)
	}
	return uc.Sessions.LogoutSession(ctx, in.SessionID)
}
