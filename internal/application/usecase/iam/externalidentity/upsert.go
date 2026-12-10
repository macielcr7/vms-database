package externalidentity

import (
	"context"
	"fmt"
	"strings"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpsertInput struct {
	IdentityProviderID uint64
	UserID             uint64
	Subject            string
	Email              string
	FullName           string
	LastLoginAt        time.Time
}

type UpsertUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc UpsertUseCase) Execute(ctx context.Context, in UpsertInput) (domainiam.ExternalIdentity, error) {
	if uc.Repo == nil {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.IdentityProviderID == 0 || in.UserID == 0 || strings.TrimSpace(in.Subject) == "" {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: identity_provider_id, user_id and subject are required", ErrInvalidInput)
	}

	entity := domainiam.ExternalIdentity{
		IdentityProviderID: in.IdentityProviderID,
		UserID:             in.UserID,
		ExternalSubject:    in.Subject,
		ExternalEmail:      in.Email,
		ExternalName:       in.FullName,
	}
	entity.Normalize()
	if in.LastLoginAt.IsZero() {
		in.LastLoginAt = time.Now().UTC()
	}

	return uc.Repo.Upsert(ctx, portsiam.ExternalIdentityUpsertParams{
		IdentityProviderID: entity.IdentityProviderID,
		UserID:             entity.UserID,
		ExternalSubject:    entity.ExternalSubject,
		ExternalEmail:      entity.ExternalEmail,
		ExternalName:       entity.ExternalName,
		LastLoginAt:        in.LastLoginAt.UTC(),
	})
}
