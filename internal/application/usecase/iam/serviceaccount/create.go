package serviceaccount

import (
	"context"
	"fmt"
	"strings"

	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	"github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type CreateInput struct {
	ClientID       string
	ClientSecret   string
	Name           string
	Description    string
	RoleID         uint64
	Status         string
	SecretIssuance *idempotency.ExecutionRef
}

type CreateUseCase struct {
	Repo   portsiam.ServiceAccountRepository
	Hasher portssecurity.PasswordHasher
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainiam.ServiceAccount, error) {
	if uc.Repo == nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Hasher == nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: hasher is required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.ClientSecret) == "" {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: client_secret is required", ErrInvalidInput)
	}

	item, err := domainiam.NewServiceAccount(domainiam.NewServiceAccountParams{
		ClientID:    in.ClientID,
		Name:        in.Name,
		Description: in.Description,
		RoleID:      in.RoleID,
		Status:      in.Status,
	})
	if err != nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	hash, err := uc.Hasher.Hash(in.ClientSecret)
	if err != nil {
		return domainiam.ServiceAccount{}, err
	}

	return uc.Repo.Create(ctx, portsiam.ServiceAccountCreateParams{
		ClientID:         item.ClientID,
		ClientSecretHash: hash,
		Name:             item.Name,
		Description:      item.Description,
		RoleID:           item.RoleID,
		Status:           string(item.Status),
		SecretIssuance:   in.SecretIssuance,
	})
}
