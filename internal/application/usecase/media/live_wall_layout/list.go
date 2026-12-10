package live_wall_layout

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListInput struct {
	UserID uint64
	RoleID uint64
}

type ListUseCase struct {
	Repo portsmedia.LiveWallLayoutRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) ([]domainmedia.LiveWallLayout, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.UserID == 0 {
		return nil, fmt.Errorf("%w: user_id is required", ErrInvalidInput)
	}
	items, err := uc.Repo.ListVisible(ctx, in.UserID, in.RoleID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		return []domainmedia.LiveWallLayout{}, nil
	}
	return items, nil
}
