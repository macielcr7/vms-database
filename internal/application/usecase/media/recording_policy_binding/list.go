package recording_policy_binding

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListInput struct {
	ScopeKind string
	ScopeIDs  []uint64
}

type ListUseCase struct {
	Repo portsmedia.RecordingPolicyBindingRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) ([]domainmedia.RecordingPolicyBinding, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	filter, err := domainmedia.NewRecordingPolicyBindingListFilter(domainmedia.RecordingPolicyBindingListFilter{
		ScopeKind: in.ScopeKind,
		ScopeIDs:  append([]uint64(nil), in.ScopeIDs...),
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	items, err := uc.Repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domainmedia.RecordingPolicyBinding{}, nil
	}
	return items, nil
}
