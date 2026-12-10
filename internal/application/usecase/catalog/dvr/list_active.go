package dvr

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type ListActiveUseCase struct {
	Repo portscatalog.DvrReadRepository
}

func (uc ListActiveUseCase) Execute(ctx context.Context) ([]domaincatalog.Dvr, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	items, err := uc.Repo.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domaincatalog.Dvr{}, nil
	}
	return items, nil
}
