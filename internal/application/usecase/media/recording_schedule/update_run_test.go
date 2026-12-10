package recording_schedule

import (
	"context"
	"errors"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type updateRunScheduleRepoSpy struct {
	scheduleID uint64
	lastRun    *time.Time
	nextRun    time.Time
	updated    bool
	err        error
}

func (s *updateRunScheduleRepoSpy) ListDue(context.Context, time.Time, uint32) ([]domainmedia.RecordingSchedule, error) {
	return nil, nil
}

func (s *updateRunScheduleRepoSpy) Create(context.Context, domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	return domainmedia.RecordingSchedule{}, nil
}
func (s *updateRunScheduleRepoSpy) List(context.Context, portsmedia.RecordingScheduleListFilter, portscommon.Pagination) ([]domainmedia.RecordingSchedule, uint64, error) {
	return nil, 0, nil
}
func (s *updateRunScheduleRepoSpy) Update(context.Context, uint64, domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	return domainmedia.RecordingSchedule{}, nil
}
func (s *updateRunScheduleRepoSpy) Delete(context.Context, uint64) (bool, error) {
	return false, nil
}
func (s *updateRunScheduleRepoSpy) UpdateRun(_ context.Context, scheduleID uint64, lastRun *time.Time, nextRun time.Time) (bool, error) {
	s.scheduleID = scheduleID
	s.lastRun = lastRun
	s.nextRun = nextRun
	return s.updated, s.err
}

func TestUpdateRunUseCase_RequiresRepo(t *testing.T) {
	_, err := (UpdateRunUseCase{}).Execute(context.Background(), UpdateRunInput{ScheduleID: 1, NextRunTime: time.Now()})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestUpdateRunUseCase_ValidatesInput(t *testing.T) {
	repo := &updateRunScheduleRepoSpy{}

	_, err := (UpdateRunUseCase{Repo: repo}).Execute(context.Background(), UpdateRunInput{NextRunTime: time.Now()})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for schedule id, got %v", err)
	}

	_, err = (UpdateRunUseCase{Repo: repo}).Execute(context.Background(), UpdateRunInput{ScheduleID: 1})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for next run, got %v", err)
	}
}

func TestUpdateRunUseCase_NormalizesTimes(t *testing.T) {
	repo := &updateRunScheduleRepoSpy{updated: true}
	lastRun := time.Date(2026, 3, 14, 9, 0, 0, 0, time.FixedZone("x", -3*3600))
	nextRun := time.Date(2026, 3, 14, 10, 0, 0, 0, time.FixedZone("x", -3*3600))

	updated, err := (UpdateRunUseCase{Repo: repo}).Execute(context.Background(), UpdateRunInput{
		ScheduleID:  7,
		LastRunTime: &lastRun,
		NextRunTime: nextRun,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !updated || repo.scheduleID != 7 {
		t.Fatalf("updated=%v scheduleID=%d", updated, repo.scheduleID)
	}
	if repo.lastRun == nil || !repo.lastRun.Equal(lastRun.UTC()) || !repo.nextRun.Equal(nextRun.UTC()) {
		t.Fatalf("lastRun=%v nextRun=%v", repo.lastRun, repo.nextRun)
	}
}
