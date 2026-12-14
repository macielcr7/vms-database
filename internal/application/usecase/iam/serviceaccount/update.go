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

type UpdatePatch struct {
	ClientSecret *string
	Name         *string
	Description  *string
	RoleID       *uint64
	Status       *string
}

type UpdateInput struct {
	ServiceAccountID uint64
	Patch            UpdatePatch
	SecretIssuance   *idempotency.ExecutionRef
}

type UpdateUseCase struct {
	Repo   portsiam.ServiceAccountRepository
	Hasher portssecurity.PasswordHasher
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainiam.ServiceAccount, error) {
	if uc.Repo == nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Hasher == nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: hasher is required", ErrInvalidInput)
	}
	if in.ServiceAccountID == 0 {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: service_account_id is required", ErrInvalidInput)
	}

	dp := domainiam.ServiceAccountUpdatePatch{
		Name:        in.Patch.Name,
		Description: in.Patch.Description,
		RoleID:      in.Patch.RoleID,
		Status:      in.Patch.Status,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return domainiam.ServiceAccount{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	var clientSecretHash *string
	if in.Patch.ClientSecret != nil {
		value := strings.TrimSpace(*in.Patch.ClientSecret)
		if value == "" {
			return domainiam.ServiceAccount{}, fmt.Errorf("%w: client_secret is required", ErrInvalidInput)
		}
		hash, err := uc.Hasher.Hash(value)
		if err != nil {
			return domainiam.ServiceAccount{}, err
		}
		clientSecretHash = &hash
	}

	return uc.Repo.Update(ctx, in.ServiceAccountID, portsiam.ServiceAccountUpdatePatch{
		ClientSecretHash: clientSecretHash,
		Name:             dp.Name,
		Description:      dp.Description,
		RoleID:           dp.RoleID,
		Status:           dp.Status,
		SecretIssuance:   in.SecretIssuance,
	})
}
