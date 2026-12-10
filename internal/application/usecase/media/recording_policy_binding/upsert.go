package recording_policy_binding

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpsertInput struct {
	ScopeKind         string
	ScopeID           uint64
	RecordingPolicyID uint64
	RetentionDays     uint32
	CreatedBy         uint64
	UpdatedBy         uint64
}

type UpsertUseCase struct {
	Repo portsmedia.RecordingPolicyBindingRepository
}

func (uc UpsertUseCase) Execute(ctx context.Context, in UpsertInput) (domainmedia.RecordingPolicyBinding, error) {
	if uc.Repo == nil {
		return domainmedia.RecordingPolicyBinding{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	params, err := domainmedia.NewRecordingPolicyBindingParams(domainmedia.RecordingPolicyBindingParams{
		ScopeKind:         in.ScopeKind,
		ScopeID:           in.ScopeID,
		RecordingPolicyID: in.RecordingPolicyID,
		RetentionDays:     in.RetentionDays,
		CreatedBy:         in.CreatedBy,
		UpdatedBy:         in.UpdatedBy,
	})
	if err != nil {
		return domainmedia.RecordingPolicyBinding{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Upsert(ctx, params)
}
