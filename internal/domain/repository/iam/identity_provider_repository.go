package iam

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
)

type IdentityProviderUpsertParams struct {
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

type IdentityProviderRepository interface {
	GetByProviderKey(ctx context.Context, providerKey string) (domainiam.IdentityProvider, error)
	List(ctx context.Context) ([]domainiam.IdentityProvider, error)
	Upsert(ctx context.Context, p IdentityProviderUpsertParams) (domainiam.IdentityProvider, error)
}
