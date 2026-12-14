package externalidentity

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpsertInput struct {
	CreateOnly                 bool
	ExpectedExternalIdentityID uint64
	ExpectedIssuer             string
	IdentityProviderID         uint64
	UserID                     uint64
	Subject                    string
	Email                      string
	FullName                   string
	LastLoginAt                time.Time
}

type UpsertUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc UpsertUseCase) Execute(ctx context.Context, in UpsertInput) (domainiam.ExternalIdentity, error) {
	if uc.Repo == nil {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.IdentityProviderID == 0 || in.UserID == 0 || in.Subject == "" {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: identity_provider_id, user_id and subject are required", ErrInvalidInput)
	}
	if !utf8.ValidString(in.Subject) || utf8.RuneCountInString(in.Subject) > 255 {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: subject must be at most 255 characters", ErrInvalidInput)
	}
	if in.CreateOnly && in.ExpectedExternalIdentityID != 0 {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: create_only cannot require an existing binding", ErrInvalidInput)
	}

	entity := domainiam.ExternalIdentity{
		IdentityProviderID: in.IdentityProviderID,
		UserID:             in.UserID,
		ExternalSubject:    in.Subject,
		ExternalEmail:      in.Email,
		ExternalName:       in.FullName,
	}
	entity.Normalize()
	if in.CreateOnly {
		in.LastLoginAt = time.Time{}
	} else if in.LastLoginAt.IsZero() {
		in.LastLoginAt = time.Now().UTC()
	}

	return uc.Repo.Upsert(ctx, portsiam.ExternalIdentityUpsertParams{
		CreateOnly:                 in.CreateOnly,
		ExpectedExternalIdentityID: in.ExpectedExternalIdentityID,
		ExpectedIssuer:             strings.TrimSpace(in.ExpectedIssuer),
		IdentityProviderID:         entity.IdentityProviderID,
		UserID:                     entity.UserID,
		ExternalSubject:            entity.ExternalSubject,
		ExternalEmail:              entity.ExternalEmail,
		ExternalName:               entity.ExternalName,
		LastLoginAt:                in.LastLoginAt.UTC(),
	})
}
