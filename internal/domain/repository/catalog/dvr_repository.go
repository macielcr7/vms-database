package catalog

import (
	"context"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type DvrListFilter struct {
	CondominiumID uint64
	Status       string
	Manufacturer string
	Query        string
}

type DvrCreateParams struct {
	Name            string
	Description     string
	CondominiumID   uint64
	IPAddress       string
	Port            int
	Username        string
	Password        string
	Manufacturer    string
	Model           string
	FirmwareVersion string
	SerialNumber    string
	Status          string
	MaxChannels     int
}

type DvrUpdatePatch struct {
	Name            *string
	Description     *string
	CondominiumID   *uint64
	IPAddress       *string
	Port            *int
	Username        *string
	Password        *string
	Manufacturer    *string
	Model           *string
	FirmwareVersion *string
	SerialNumber    *string
	Status          *string
	MaxChannels     *int
}

type DvrReadRepository interface {
	ListActive(ctx context.Context) ([]domaincatalog.Dvr, error)
	Get(ctx context.Context, dvrID uint64) (domaincatalog.Dvr, error)
	List(ctx context.Context, filter DvrListFilter, p portscommon.Pagination) ([]domaincatalog.Dvr, uint64, error)
}

type DvrWriteRepository interface {
	Create(ctx context.Context, p DvrCreateParams) (domaincatalog.Dvr, error)
	Update(ctx context.Context, dvrID uint64, patch DvrUpdatePatch) (domaincatalog.Dvr, error)
	Delete(ctx context.Context, dvrID uint64) (bool, error)
}

type DvrRepository interface {
	DvrReadRepository
	DvrWriteRepository
}
