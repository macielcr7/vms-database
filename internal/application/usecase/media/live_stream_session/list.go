package live_stream_session

import (
	"context"
	"fmt"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListInput struct {
	Filter     portsmedia.LiveStreamSessionListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items []domainmedia.LiveStreamSession
	Total uint64
}

type ListUseCase struct {
	Repo  portsmedia.LiveStreamSessionRepository
	Clock portstime.Clock
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) (ListOutput, error) {
	if uc.Repo == nil {
		return ListOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Clock == nil {
		return ListOutput{}, fmt.Errorf("%w: clock is required", ErrInvalidInput)
	}

	items, total, err := uc.Repo.List(ctx, in.Filter, in.Pagination, uc.Clock.Now().UTC())
	if err != nil {
		return ListOutput{}, err
	}
	if items == nil {
		items = []domainmedia.LiveStreamSession{}
	}
	return ListOutput{Items: items, Total: total}, nil
}
