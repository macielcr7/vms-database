package recording_policy_binding

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type DeleteInput struct {
	ScopeKind string
	ScopeID   uint64
}

type DeleteUseCase struct {
	Repo portsmedia.RecordingPolicyBindingRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	filter, err := domainmedia.NewRecordingPolicyBindingListFilter(domainmedia.RecordingPolicyBindingListFilter{
		ScopeKind: in.ScopeKind,
		ScopeIDs:  []uint64{in.ScopeID},
	})
	if err != nil || len(filter.ScopeIDs) != 1 {
		if err == nil {
			err = fmt.Errorf("scope_id is required")
		}
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Delete(ctx, filter.ScopeKind, filter.ScopeIDs[0])
}
