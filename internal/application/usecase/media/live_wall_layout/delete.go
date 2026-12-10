package live_wall_layout

import (
	"context"
	"fmt"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type DeleteInput struct {
	LayoutID     uint64
	OwnerUserID  uint64
}

type DeleteUseCase struct {
	Repo portsmedia.LiveWallLayoutRepository
}

func (uc DeleteUseCase) Execute(ctx context.Context, in DeleteInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.LayoutID == 0 {
		return false, fmt.Errorf("%w: layout_id is required", ErrInvalidInput)
	}
	if in.OwnerUserID == 0 {
		return false, fmt.Errorf("%w: owner_user_id is required", ErrInvalidInput)
	}
	return uc.Repo.Delete(ctx, in.LayoutID, in.OwnerUserID)
}
