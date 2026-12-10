package permission

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type CreateInput struct {
	Permission string
	Status     string

	Description string
}

type CreateUseCase struct {
	Repo portsiam.PermissionRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainiam.Permission, error) {
	if uc.Repo == nil {
		return domainiam.Permission{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	p, err := domainiam.NewPermission(domainiam.NewPermissionParams{
		Permission:  in.Permission,
		Description: in.Description,
		Status:      in.Status,
	})
	if err != nil {
		return domainiam.Permission{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Create(ctx, portsiam.PermissionCreateParams{
		Permission:  p.Permission,
		Description: p.Description,
		Status:      string(p.Status),
	})
}
