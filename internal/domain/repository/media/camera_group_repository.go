package media

import (
	"context"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type CameraGroupParams struct {
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

type CameraGroupRepository interface {
	ListVisible(ctx context.Context, userID, roleID uint64) ([]domainmedia.CameraGroup, error)
	Create(ctx context.Context, p CameraGroupParams) (domainmedia.CameraGroup, error)
	Update(ctx context.Context, groupID uint64, p CameraGroupParams) (domainmedia.CameraGroup, error)
	Delete(ctx context.Context, groupID, ownerUserID uint64) (bool, error)
}
