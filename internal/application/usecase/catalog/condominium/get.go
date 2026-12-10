package condominium

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type GetInput struct {
	CondominiumID uint64 `valid:"required"`
}

type GetUseCase struct {
	Repo portscatalog.CondominiumRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domaincatalog.Condominium, error) {
	if uc.Repo == nil {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CondominiumID == 0 {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: condominium_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Get(ctx, in.CondominiumID)
}
