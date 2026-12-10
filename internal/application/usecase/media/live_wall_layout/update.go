package live_wall_layout

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateInput struct {
	LayoutID        uint64
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	GridPreset     string
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

type UpdateUseCase struct {
	Repo portsmedia.LiveWallLayoutRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainmedia.LiveWallLayout, error) {
	if uc.Repo == nil {
		return domainmedia.LiveWallLayout{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.LayoutID == 0 {
		return domainmedia.LiveWallLayout{}, fmt.Errorf("%w: layout_id is required", ErrInvalidInput)
	}
	params, err := domainmedia.NewLiveWallLayoutParams(domainmedia.LiveWallLayoutParams{
		Name:           in.Name,
		OwnerUserID:    in.OwnerUserID,
		DvrID:          in.DvrID,
		GridPreset:     in.GridPreset,
		CameraIDs:      in.CameraIDs,
		SharedWithRole: in.SharedWithRole,
		SharedRoleID:   in.SharedRoleID,
	})
	if err != nil {
		return domainmedia.LiveWallLayout{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Update(ctx, in.LayoutID, portsmedia.LiveWallLayoutParams{
		Name:           params.Name,
		OwnerUserID:    params.OwnerUserID,
		DvrID:          params.DvrID,
		GridPreset:     params.GridPreset,
		CameraIDs:      params.CameraIDs,
		SharedWithRole: params.SharedWithRole,
		SharedRoleID:   params.SharedRoleID,
	})
}
