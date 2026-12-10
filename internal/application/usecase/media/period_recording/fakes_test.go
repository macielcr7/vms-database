package period_recording

import (
	"context"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fakePeriodRecordingRepo struct{}

func (fakePeriodRecordingRepo) Create(context.Context, portsmedia.PeriodRecordingCreateParams) (domainmedia.PeriodRecording, error) {
	return domainmedia.PeriodRecording{}, nil
}

func (fakePeriodRecordingRepo) List(context.Context, portsmedia.PeriodRecordingListFilter, portscommon.Pagination) ([]domainmedia.PeriodRecording, uint64, error) {
	return nil, 0, nil
}

func (fakePeriodRecordingRepo) Get(context.Context, uint64) (domainmedia.PeriodRecording, error) {
	return domainmedia.PeriodRecording{}, nil
}

func (fakePeriodRecordingRepo) UpdateStatus(context.Context, uint64, portsmedia.PeriodRecordingUpdateStatusPatch) (bool, error) {
	return true, nil
}
