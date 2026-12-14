package externalidentity

import (
	"context"
	"fmt"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type DeleteInput struct {
	ExternalIdentityID uint64
	ExpectedUserID     uint64
}

type DeleteUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) error {
	if uc.Repo == nil {
		return fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ExternalIdentityID == 0 {
		return fmt.Errorf("%w: external_identity_id is required", ErrInvalidInput)
	}
	return uc.Repo.Delete(ctx, in.ExternalIdentityID, in.ExpectedUserID)
}
