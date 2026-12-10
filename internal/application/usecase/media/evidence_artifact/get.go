package evidence_artifact

import (
	"context"
	"fmt"
	"strings"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type GetInput struct {
	Kind string
	ID   uint64
}

type GetUseCase struct {
	Repo portsmedia.EvidenceArtifactRepository
}

func (uc GetUseCase) Execute(ctx context.Context, in GetInput) (domainmedia.EvidenceArtifact, error) {
	if uc.Repo == nil {
		return domainmedia.EvidenceArtifact{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" || in.ID == 0 {
		return domainmedia.EvidenceArtifact{}, fmt.Errorf("%w: kind and id are required", ErrInvalidInput)
	}

	return uc.Repo.Get(ctx, kind, in.ID)
}
