package recording_schedule

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time { return c.now }

type createUpdateScheduleRepoSpy struct {
	createParams domainmedia.RecordingScheduleParams
	updateID     uint64
	updateParams domainmedia.RecordingScheduleParams
}

func (s *createUpdateScheduleRepoSpy) Create(_ context.Context, p domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	s.createParams = p
	return domainmedia.RecordingSchedule{ID: 1, RetentionDays: p.RetentionDays, NextRunTime: p.NextRunTime}, nil
}

func (s *createUpdateScheduleRepoSpy) List(context.Context, portsmedia.RecordingScheduleListFilter, portscommon.Pagination) ([]domainmedia.RecordingSchedule, uint64, error) {
	return nil, 0, nil
}

func (s *createUpdateScheduleRepoSpy) Update(_ context.Context, scheduleID uint64, p domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	s.updateID = scheduleID
	s.updateParams = p
	return domainmedia.RecordingSchedule{ID: scheduleID, RetentionDays: p.RetentionDays, NextRunTime: p.NextRunTime}, nil
}

func (s *createUpdateScheduleRepoSpy) Delete(context.Context, uint64) (bool, error) {
	return false, nil
}

func (s *createUpdateScheduleRepoSpy) ListDue(context.Context, time.Time, uint32) ([]domainmedia.RecordingSchedule, error) {
	return nil, nil
}

func (s *createUpdateScheduleRepoSpy) UpdateRun(context.Context, uint64, *time.Time, time.Time) (bool, error) {
	return false, nil
}

func TestCreateUseCase_UsesScheduleWindowOnly(t *testing.T) {
	repo := &createUpdateScheduleRepoSpy{}
	clock := fixedClock{now: time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)}

	_, err := (CreateUseCase{Repo: repo, Clock: clock}).Execute(context.Background(), CreateInput{
		DvrID:        10,
		CameraID:     21,
		UserID:       55,
		ScheduleName: "Turno noite",
		Enabled:      true,
		StartTime:    "22:00:00",
		EndTime:      "06:00:00",
		DaysOfWeek:   []uint32{1, 2, 3, 4, 5},
		Status:       "active",
	})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if repo.createParams.RetentionDays != 0 {
		t.Fatalf("createParams=%+v", repo.createParams)
	}
}

func TestUpdateUseCase_UsesScheduleWindowOnly(t *testing.T) {
	repo := &createUpdateScheduleRepoSpy{}
	clock := fixedClock{now: time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)}

	_, err := (UpdateUseCase{Repo: repo, Clock: clock}).Execute(context.Background(), UpdateInput{
		ScheduleID:   501,
		DvrID:        10,
		CameraID:     21,
		UserID:       55,
		ScheduleName: "Turno noite",
		Enabled:      true,
		StartTime:    "22:00:00",
		EndTime:      "06:00:00",
		DaysOfWeek:   []uint32{1, 2, 3, 4, 5},
		Status:       "active",
	})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if repo.updateID != 501 {
		t.Fatalf("updateID=%d", repo.updateID)
	}
	if repo.updateParams.RetentionDays != 0 {
		t.Fatalf("updateParams=%+v", repo.updateParams)
	}
}
