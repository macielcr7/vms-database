package iam

import (
	"context"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type ExternalIdentityListFilter struct {
	IdentityProviderID      uint64
	Query                   string
	DelegatedAssignableOnly bool
}

type ExternalIdentityUpsertParams struct {
	CreateOnly                 bool
	ExpectedExternalIdentityID uint64
	ExpectedIssuer             string
	IdentityProviderID         uint64
	UserID                     uint64
	ExternalSubject            string
	ExternalEmail              string
	ExternalName               string
	LastLoginAt                time.Time
}

type ExternalIdentityCounts struct {
	Total       uint64
	UniqueUsers uint64
}

type ExternalIdentityRepository interface {
	List(ctx context.Context, filter ExternalIdentityListFilter, p portscommon.Pagination) ([]domainiam.ExternalIdentity, ExternalIdentityCounts, error)
	GetByID(ctx context.Context, externalIdentityID uint64) (domainiam.ExternalIdentity, error)
	GetByProviderAndSubject(ctx context.Context, identityProviderID uint64, subject string) (domainiam.ExternalIdentity, error)
	GetByProviderAndUser(ctx context.Context, identityProviderID, userID uint64) (domainiam.ExternalIdentity, error)
	Rebind(ctx context.Context, externalIdentityID, userID, expectedUserID uint64) (domainiam.ExternalIdentity, error)
	Delete(ctx context.Context, externalIdentityID, expectedUserID uint64) error
	Upsert(ctx context.Context, p ExternalIdentityUpsertParams) (domainiam.ExternalIdentity, error)
}
