package externalidentity

import (
	"context"
	"fmt"
	"strings"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type GetByProviderSubjectInput struct {
	IdentityProviderID uint64
	Subject            string
}

type GetByProviderSubjectUseCase struct {
	Repo portsiam.ExternalIdentityRepository
}

func (uc GetByProviderSubjectUseCase) Execute(ctx context.Context, in GetByProviderSubjectInput) (domainiam.ExternalIdentity, error) {
	if uc.Repo == nil {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.IdentityProviderID == 0 || strings.TrimSpace(in.Subject) == "" {
		return domainiam.ExternalIdentity{}, fmt.Errorf("%w: identity_provider_id and subject are required", ErrInvalidInput)
	}
	return uc.Repo.GetByProviderAndSubject(ctx, in.IdentityProviderID, strings.TrimSpace(in.Subject))
}
