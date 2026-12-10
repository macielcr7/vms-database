package recording_policy

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListUseCase struct {
	Repo portsmedia.RecordingPolicyRepository
}

func (uc ListUseCase) Execute(ctx context.Context) ([]domainmedia.RecordingPolicy, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	items, err := uc.Repo.List(ctx)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domainmedia.RecordingPolicy{}, nil
	}
	return items, nil
}
