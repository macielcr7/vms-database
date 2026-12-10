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

type listDueScheduleRepoSpy struct {
	now   time.Time
	limit uint32
	items []domainmedia.RecordingSchedule
	err   error
}

func (s *listDueScheduleRepoSpy) ListDue(_ context.Context, now time.Time, limit uint32) ([]domainmedia.RecordingSchedule, error) {
	s.now = now
	s.limit = limit
	return s.items, s.err
}

func (s *listDueScheduleRepoSpy) Create(context.Context, domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	return domainmedia.RecordingSchedule{}, nil
}
func (s *listDueScheduleRepoSpy) List(context.Context, portsmedia.RecordingScheduleListFilter, portscommon.Pagination) ([]domainmedia.RecordingSchedule, uint64, error) {
	return nil, 0, nil
}
func (s *listDueScheduleRepoSpy) Update(context.Context, uint64, domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	return domainmedia.RecordingSchedule{}, nil
}
func (s *listDueScheduleRepoSpy) Delete(context.Context, uint64) (bool, error) {
	return false, nil
}
func (s *listDueScheduleRepoSpy) UpdateRun(context.Context, uint64, *time.Time, time.Time) (bool, error) {
	return false, nil
}

func TestListDueUseCase_RequiresRepo(t *testing.T) {
	_, err := (ListDueUseCase{}).Execute(context.Background(), ListDueInput{Now: time.Now()})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListDueUseCase_UsesProvidedUTCNow(t *testing.T) {
	repo := &listDueScheduleRepoSpy{items: []domainmedia.RecordingSchedule{{ID: 1}}}
	now := time.Date(2026, 3, 14, 10, 0, 0, 0, time.FixedZone("x", -3*3600))

	items, err := (ListDueUseCase{Repo: repo}).Execute(context.Background(), ListDueInput{Now: now, Limit: 15})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("items=%+v", items)
	}
	if !repo.now.Equal(now.UTC()) || repo.limit != 15 {
		t.Fatalf("now=%v limit=%d", repo.now, repo.limit)
	}
}

func TestListDueUseCase_UsesWallClockWhenNowIsZero(t *testing.T) {
	repo := &listDueScheduleRepoSpy{}

	_, err := (ListDueUseCase{Repo: repo}).Execute(context.Background(), ListDueInput{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if repo.now.IsZero() {
		t.Fatalf("expected fallback now")
	}
}
