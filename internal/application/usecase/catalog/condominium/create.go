package condominium

import (
	"context"
	"fmt"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type CreateInput struct {
	Name    string
	Address string
	Status  string
}

type CreateUseCase struct {
	Repo portscatalog.CondominiumRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domaincatalog.Condominium, error) {
	if uc.Repo == nil {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	c, err := domaincatalog.NewCondominium(domaincatalog.NewCondominiumParams{
		Name:    in.Name,
		Address: in.Address,
		Status:  in.Status,
	})
	if err != nil {
		return domaincatalog.Condominium{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Create(ctx, portscatalog.CondominiumCreateParams{
		Name:    c.Name,
		Address: c.Address,
		Status:  c.Status,
	})
}
