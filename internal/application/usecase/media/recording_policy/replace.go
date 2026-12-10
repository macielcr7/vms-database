package recording_policy

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ReplaceInput struct {
	Items []domainmedia.RecordingPolicyParams
}

type ReplaceUseCase struct {
	Repo portsmedia.RecordingPolicyRepository
}

func (uc ReplaceUseCase) Execute(ctx context.Context, in ReplaceInput) ([]domainmedia.RecordingPolicy, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	items := make([]domainmedia.RecordingPolicyParams, 0, len(in.Items))
	for _, item := range in.Items {
		params, err := domainmedia.NewRecordingPolicyParams(item)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidInput, err)
		}
		params.ID = item.ID
		params.CreatedBy = item.CreatedBy
		params.UpdatedBy = item.UpdatedBy
		params.CreatedAt = item.CreatedAt
		params.UpdatedAt = item.UpdatedAt
		items = append(items, params)
	}

	return uc.Repo.Replace(ctx, items)
}
