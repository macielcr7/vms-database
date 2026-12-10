package role

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetInput struct {
	RoleID uint64 `valid:"required"`
}

type GetUseCase struct {
	Repo portsiam.RoleRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainiam.Role, error) {
	if uc.Repo == nil {
		return domainiam.Role{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.RoleID == 0 {
		return domainiam.Role{}, fmt.Errorf("%w: role_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return domainiam.Role{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Get(ctx, in.RoleID)
}
