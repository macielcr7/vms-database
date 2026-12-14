package auth

import (
	"context"
	"fmt"
	"strings"

	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type AuthenticateUserInput struct {
	UsernameOrEmail string
	Password        string
}

type AuthenticateUserOutput struct {
	UserID              uint64
	RoleID              uint64
	CondominiumID       uint64
	ForcePasswordChange bool
	AuthGeneration      uint64
}

type AuthenticateUserUseCase struct {
	Users  portsiam.UserRepository
	Hasher portssecurity.PasswordHasher
}

func (uc AuthenticateUserUseCase) Execute(ctx context.Context, in AuthenticateUserInput) (AuthenticateUserOutput, error) {
	if uc.Users == nil {
		return AuthenticateUserOutput{}, fmt.Errorf("%w: users repo is required", ErrInvalidInput)
	}
	if uc.Hasher == nil {
		return AuthenticateUserOutput{}, fmt.Errorf("%w: hasher is required", ErrInvalidInput)
	}

	uoe := strings.TrimSpace(in.UsernameOrEmail)
	if uoe == "" {
		return AuthenticateUserOutput{}, fmt.Errorf("%w: username_or_email is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.Password) == "" {
		return AuthenticateUserOutput{}, fmt.Errorf("%w: password is required", ErrInvalidInput)
	}

	ua, err := uc.Users.GetAuthByUsernameOrEmail(ctx, uoe)
	if err != nil {
		return AuthenticateUserOutput{}, err
	}
	if ua.Status != domainiam.EntityStatusActive {
		return AuthenticateUserOutput{}, ErrUserInactive
	}

	if err := uc.Hasher.Compare(ua.PasswordHash, in.Password); err != nil {
		return AuthenticateUserOutput{}, ErrInvalidCredentials
	}

	_ = uc.Users.TouchLastLogin(ctx, ua.ID)

	return AuthenticateUserOutput{
		UserID:              ua.ID,
		RoleID:              ua.RoleID,
		CondominiumID:       ua.CondominiumID,
		ForcePasswordChange: ua.ForcePasswordChange,
		AuthGeneration:      ua.AuthGeneration,
	}, nil
}
