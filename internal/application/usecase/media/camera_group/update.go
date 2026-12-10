package camera_group

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateInput struct {
	GroupID        uint64
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

type UpdateUseCase struct {
	Repo portsmedia.CameraGroupRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainmedia.CameraGroup, error) {
	if uc.Repo == nil {
		return domainmedia.CameraGroup{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.GroupID == 0 {
		return domainmedia.CameraGroup{}, fmt.Errorf("%w: group_id is required", ErrInvalidInput)
	}
	params, err := domainmedia.NewCameraGroupParams(domainmedia.CameraGroupParams{
		Name:           in.Name,
		OwnerUserID:    in.OwnerUserID,
		DvrID:          in.DvrID,
		CameraIDs:      in.CameraIDs,
		SharedWithRole: in.SharedWithRole,
		SharedRoleID:   in.SharedRoleID,
	})
	if err != nil {
		return domainmedia.CameraGroup{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Update(ctx, in.GroupID, portsmedia.CameraGroupParams{
		Name:           params.Name,
		OwnerUserID:    params.OwnerUserID,
		DvrID:          params.DvrID,
		CameraIDs:      params.CameraIDs,
		SharedWithRole: params.SharedWithRole,
		SharedRoleID:   params.SharedRoleID,
	})
}
