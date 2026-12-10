package user

import (
	"context"
	"fmt"

	"github.com/asaskevich/govalidator"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetInput struct {
	UserID uint64 `valid:"required"`
}

type GetUseCase struct {
	Repo portsiam.UserRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainiam.User, error) {
	if uc.Repo == nil {
		return domainiam.User{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.UserID == 0 {
		return domainiam.User{}, fmt.Errorf("%w: user_id is required", ErrInvalidInput)
	}
	if ok, err := govalidator.ValidateStruct(in); !ok || err != nil {
		return domainiam.User{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Get(ctx, in.UserID)
}
