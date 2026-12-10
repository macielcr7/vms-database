package recording_schedule

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type ListInput struct {
	Filter     portsmedia.RecordingScheduleListFilter
	Pagination portscommon.Pagination
}

type ListOutput struct {
	Items []domainmedia.RecordingSchedule
	Total uint64
}

type ListUseCase struct {
	Repo portsmedia.RecordingScheduleRepository
}

func (uc ListUseCase) Execute(ctx context.Context, in ListInput) (ListOutput, error) {
	if uc.Repo == nil {
		return ListOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	items, total, err := uc.Repo.List(ctx, in.Filter, in.Pagination)
	if err != nil {
		return ListOutput{}, err
	}
	if items == nil {
		items = []domainmedia.RecordingSchedule{}
	}
	return ListOutput{Items: items, Total: total}, nil
}
