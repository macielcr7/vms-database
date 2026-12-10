package camera_group

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

type CreateUseCase struct {
	Repo portsmedia.CameraGroupRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.CameraGroup, error) {
	if uc.Repo == nil {
		return domainmedia.CameraGroup{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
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
	return uc.Repo.Create(ctx, portsmedia.CameraGroupParams{
		Name:           params.Name,
		OwnerUserID:    params.OwnerUserID,
		DvrID:          params.DvrID,
		CameraIDs:      params.CameraIDs,
		SharedWithRole: params.SharedWithRole,
		SharedRoleID:   params.SharedRoleID,
	})
}
