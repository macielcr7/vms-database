package iam

import (
	"context"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	"github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type ServiceAccountListFilter struct {
	RoleID                  uint64
	Status                  string
	Query                   string
	DelegatedAssignableOnly bool
}

type ServiceAccountCreateParams struct {
	ClientID         string
	ClientSecretHash string
	Name             string
	Description      string
	RoleID           uint64
	Status           string
	SecretIssuance   *idempotency.ExecutionRef
}

type ServiceAccountUpdatePatch struct {
	ClientSecretHash *string
	Name             *string
	Description      *string
	RoleID           *uint64
	Status           *string
	SecretIssuance   *idempotency.ExecutionRef
}

type ServiceAccountRepository interface {
	List(ctx context.Context, filter ServiceAccountListFilter, p portscommon.Pagination) ([]domainiam.ServiceAccount, uint64, error)
	Get(ctx context.Context, serviceAccountID uint64) (domainiam.ServiceAccount, error)
	Create(ctx context.Context, p ServiceAccountCreateParams) (domainiam.ServiceAccount, error)
	Update(ctx context.Context, serviceAccountID uint64, patch ServiceAccountUpdatePatch) (domainiam.ServiceAccount, error)
	Delete(ctx context.Context, serviceAccountID uint64) (bool, error)

	GetAuthByClientID(ctx context.Context, clientID string) (domainiam.ServiceAccountAuth, error)
	TouchLastUsed(ctx context.Context, serviceAccountID uint64) error
}
