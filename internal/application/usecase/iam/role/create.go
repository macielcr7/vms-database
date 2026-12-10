package role

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type CreateInput struct {
	Name   string
	Status string

	Description         string
	DelegatedAssignable bool
}

type CreateUseCase struct {
	Repo portsiam.RoleRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainiam.Role, error) {
	if uc.Repo == nil {
		return domainiam.Role{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	r, err := domainiam.NewRole(domainiam.NewRoleParams{
		Name:                in.Name,
		Description:         in.Description,
		Status:              in.Status,
		DelegatedAssignable: in.DelegatedAssignable,
	})
	if err != nil {
		return domainiam.Role{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Create(ctx, portsiam.RoleCreateParams{
		Name:                r.Name,
		Description:         r.Description,
		Status:              string(r.Status),
		DelegatedAssignable: r.DelegatedAssignable,
	})
}
