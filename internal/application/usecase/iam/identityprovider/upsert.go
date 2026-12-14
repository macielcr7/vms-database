package identityprovider

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpsertInput struct {
	CreateOnly                    bool
	UpdateOnly                    bool
	ProviderKey                   string
	Name                          string
	Type                          string
	IssuerURL                     string
	ClientID                      string
	ClientSecret                  *string
	RedirectURL                   string
	Scopes                        []string
	AllowEmailLinking             bool
	AllowedEmailDomains           []string
	RequiredClaims                []domainiam.IdentityProviderRequiredClaim
	SyncEmail                     bool
	SyncFullName                  bool
	SyncRole                      bool
	DepartmentClaimKey            string
	RoleClaimKey                  string
	DefaultRoleID                 uint64
	RoleMappings                  []domainiam.IdentityProviderRoleMapping
	ApplyEmailLinkingPolicy       bool
	ApplyAllowedEmailDomainPolicy bool
	ApplyRequiredClaimsPolicy     bool
	ApplyProfileSyncPolicy        bool
	ApplyRoleMappingConfig        bool
	Status                        string
}

type UpsertUseCase struct {
	Repo portsiam.IdentityProviderRepository
}

func (uc UpsertUseCase) Execute(ctx context.Context, in UpsertInput) (domainiam.IdentityProvider, error) {
	if uc.Repo == nil {
		return domainiam.IdentityProvider{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CreateOnly && in.UpdateOnly {
		return domainiam.IdentityProvider{}, fmt.Errorf("%w: create_only and update_only are mutually exclusive", ErrInvalidInput)
	}

	provider := domainiam.IdentityProvider{
		ProviderKey:         in.ProviderKey,
		Name:                in.Name,
		Type:                in.Type,
		IssuerURL:           in.IssuerURL,
		ClientID:            in.ClientID,
		RedirectURL:         in.RedirectURL,
		Scopes:              in.Scopes,
		AllowEmailLinking:   in.AllowEmailLinking,
		AllowedEmailDomains: in.AllowedEmailDomains,
		RequiredClaims:      in.RequiredClaims,
		SyncEmail:           in.SyncEmail,
		SyncFullName:        in.SyncFullName,
		SyncRole:            in.SyncRole,
		DepartmentClaimKey:  in.DepartmentClaimKey,
		RoleClaimKey:        in.RoleClaimKey,
		DefaultRoleID:       in.DefaultRoleID,
		RoleMappings:        in.RoleMappings,
		Status:              domainiam.EntityStatus(in.Status),
	}
	if in.ClientSecret != nil {
		provider.ClientSecret = *in.ClientSecret
	}
	provider.Normalize()
	if provider.ProviderKey == "" || provider.Name == "" {
		return domainiam.IdentityProvider{}, fmt.Errorf("%w: provider_key and name are required", ErrInvalidInput)
	}
	if !in.CreateOnly && !in.UpdateOnly && (provider.ClientID != "" || provider.ClientSecret != "" || provider.RedirectURL != "" || len(provider.Scopes) != 0) {
		return domainiam.IdentityProvider{}, fmt.Errorf("%w: specifying a connection requires create_only or update_only", ErrInvalidInput)
	}

	var clientSecret *string
	if in.ClientSecret != nil {
		value := provider.ClientSecret
		clientSecret = &value
	}

	return uc.Repo.Upsert(ctx, portsiam.IdentityProviderUpsertParams{
		CreateOnly:                    in.CreateOnly,
		UpdateOnly:                    in.UpdateOnly,
		ProviderKey:                   provider.ProviderKey,
		Name:                          provider.Name,
		Type:                          provider.Type,
		IssuerURL:                     provider.IssuerURL,
		ClientID:                      provider.ClientID,
		ClientSecret:                  clientSecret,
		RedirectURL:                   provider.RedirectURL,
		Scopes:                        provider.Scopes,
		AllowEmailLinking:             provider.AllowEmailLinking,
		AllowedEmailDomains:           provider.AllowedEmailDomains,
		RequiredClaims:                provider.RequiredClaims,
		SyncEmail:                     provider.SyncEmail,
		SyncFullName:                  provider.SyncFullName,
		SyncRole:                      provider.SyncRole,
		DepartmentClaimKey:            provider.DepartmentClaimKey,
		RoleClaimKey:                  provider.RoleClaimKey,
		DefaultRoleID:                 provider.DefaultRoleID,
		RoleMappings:                  provider.RoleMappings,
		ApplyEmailLinkingPolicy:       in.ApplyEmailLinkingPolicy,
		ApplyAllowedEmailDomainPolicy: in.ApplyAllowedEmailDomainPolicy,
		ApplyRequiredClaimsPolicy:     in.ApplyRequiredClaimsPolicy,
		ApplyProfileSyncPolicy:        in.ApplyProfileSyncPolicy,
		ApplyRoleMappingConfig:        in.ApplyRoleMappingConfig,
		Status:                        string(provider.Status),
	})
}
