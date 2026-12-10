package condominium

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type UpdateInput struct {
	CondominiumID uint64
	Patch         domaincatalog.CondominiumUpdatePatch
}

type UpdateUseCase struct {
	Repo portscatalog.CondominiumRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domaincatalog.Condominium, error) {
	if uc.Repo == nil {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.CondominiumID == 0 {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: condominium_id is required", ErrInvalidInput)
	}

	in.Patch.Normalize()
	if err := in.Patch.Validate(); err != nil {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.CondominiumID, portscatalog.CondominiumUpdatePatch{
		Name:    in.Patch.Name,
		Address: in.Patch.Address,
		Status:  in.Patch.Status,
	})
}
