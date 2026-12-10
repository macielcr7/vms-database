package media

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type recordingScheduleRepositoryStub struct{}

func (recordingScheduleRepositoryStub) Create(context.Context, domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	return domainmedia.RecordingSchedule{ID: 2}, nil
}
func (recordingScheduleRepositoryStub) List(context.Context, RecordingScheduleListFilter, portscommon.Pagination) ([]domainmedia.RecordingSchedule, uint64, error) {
	return []domainmedia.RecordingSchedule{{ID: 3}}, 1, nil
}
func (recordingScheduleRepositoryStub) Update(context.Context, uint64, domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	return domainmedia.RecordingSchedule{ID: 4}, nil
}
func (recordingScheduleRepositoryStub) Delete(context.Context, uint64) (bool, error) {
	return true, nil
}
func (recordingScheduleRepositoryStub) ListDue(context.Context, time.Time, uint32) ([]domainmedia.RecordingSchedule, error) {
	return []domainmedia.RecordingSchedule{{ID: 1}}, nil
}

func (recordingScheduleRepositoryStub) UpdateRun(context.Context, uint64, *time.Time, time.Time) (bool, error) {
	return true, nil
}

func TestRecordingScheduleRepository_InterfaceContract(t *testing.T) {
	var repo RecordingScheduleRepository = recordingScheduleRepositoryStub{}

	items, err := repo.ListDue(context.Background(), time.Now(), 10)
	if err != nil {
		t.Fatalf("ListDue error: %v", err)
	}
	if len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("items=%+v", items)
	}

	updated, err := repo.UpdateRun(context.Background(), 7, nil, time.Now())
	if err != nil {
		t.Fatalf("UpdateRun error: %v", err)
	}
	if !updated {
		t.Fatalf("expected updated=true")
	}
}
