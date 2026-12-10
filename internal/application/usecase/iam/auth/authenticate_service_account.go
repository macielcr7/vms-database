package auth

import (
	"context"
	"fmt"
	"strings"

	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type AuthenticateServiceAccountInput struct {
	ClientID     string
	ClientSecret string
}

type AuthenticateServiceAccountOutput struct {
	ServiceAccountID uint64
	ClientID         string
	RoleID           uint64
}

type AuthenticateServiceAccountUseCase struct {
	ServiceAccounts portsiam.ServiceAccountRepository
	Hasher          portssecurity.PasswordHasher
}

func (uc AuthenticateServiceAccountUseCase) Execute(ctx context.Context, in AuthenticateServiceAccountInput) (AuthenticateServiceAccountOutput, error) {
	if uc.ServiceAccounts == nil {
		return AuthenticateServiceAccountOutput{}, fmt.Errorf("%w: service accounts repo is required", ErrInvalidInput)
	}
	if uc.Hasher == nil {
		return AuthenticateServiceAccountOutput{}, fmt.Errorf("%w: hasher is required", ErrInvalidInput)
	}

	clientID := strings.TrimSpace(in.ClientID)
	if clientID == "" {
		return AuthenticateServiceAccountOutput{}, fmt.Errorf("%w: client_id is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.ClientSecret) == "" {
		return AuthenticateServiceAccountOutput{}, fmt.Errorf("%w: client_secret is required", ErrInvalidInput)
	}

	authAccount, err := uc.ServiceAccounts.GetAuthByClientID(ctx, clientID)
	if err != nil {
		return AuthenticateServiceAccountOutput{}, err
	}
	if authAccount.Status != domainiam.EntityStatusActive {
		return AuthenticateServiceAccountOutput{}, ErrUserInactive
	}
	if err := uc.Hasher.Compare(authAccount.ClientSecretHash, in.ClientSecret); err != nil {
		return AuthenticateServiceAccountOutput{}, ErrInvalidCredentials
	}
	_ = uc.ServiceAccounts.TouchLastUsed(ctx, authAccount.ID)

	return AuthenticateServiceAccountOutput{
		ServiceAccountID: authAccount.ID,
		ClientID:         authAccount.ClientID,
		RoleID:           authAccount.RoleID,
	}, nil
}
