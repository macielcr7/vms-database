package media

import (
	"context"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type LiveWallLayoutParams struct {
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	GridPreset     string
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

type LiveWallLayoutRepository interface {
	ListVisible(ctx context.Context, userID, roleID uint64) ([]domainmedia.LiveWallLayout, error)
	Create(ctx context.Context, p LiveWallLayoutParams) (domainmedia.LiveWallLayout, error)
	Update(ctx context.Context, layoutID uint64, p LiveWallLayoutParams) (domainmedia.LiveWallLayout, error)
	Delete(ctx context.Context, layoutID, ownerUserID uint64) (bool, error)
}
