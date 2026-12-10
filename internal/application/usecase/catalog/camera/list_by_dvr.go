package camera

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type ListByDvrInput struct {
	DvrID uint64 `valid:"required"`
}

type ListByDvrUseCase struct {
	Repo portscatalog.CameraReadRepository
}

func (uc ListByDvrUseCase) Execute(ctx context.Context, in ListByDvrInput) ([]domaincatalog.Camera, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.DvrID == 0 {
		return nil, fmt.Errorf("%w: dvr_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	items, err := uc.Repo.ListByDvr(ctx, in.DvrID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domaincatalog.Camera{}, nil
	}
	return items, nil
}
