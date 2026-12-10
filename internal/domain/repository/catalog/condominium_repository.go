package catalog

import (
	"context"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type CondominiumListFilter struct {
	Status string
	Query  string
}

type CondominiumCreateParams struct {
	Name    string
	Address string
	Status  string
}

type CondominiumUpdatePatch struct {
	Name    *string
	Address *string
	Status  *string
}

type CondominiumRepository interface {
	List(ctx context.Context, filter CondominiumListFilter, p portscommon.Pagination) ([]domaincatalog.Condominium, uint64, error)
	Count(ctx context.Context, filter CondominiumListFilter) (uint64, error)
	Get(ctx context.Context, condominiumID uint64) (domaincatalog.Condominium, error)
	Create(ctx context.Context, p CondominiumCreateParams) (domaincatalog.Condominium, error)
	Update(ctx context.Context, condominiumID uint64, patch CondominiumUpdatePatch) (domaincatalog.Condominium, error)
	Delete(ctx context.Context, condominiumID uint64) (bool, error)
}
