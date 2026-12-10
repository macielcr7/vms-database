package replay

import (
	"context"
	"errors"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type listExpiredReplayRepoSpy struct {
	fakeReplayRepo
	createdBefore      time.Time
	statuses           []string
	conversionStatuses []string
	limit              uint32
	items              []domainmedia.ReplaySession
	err                error
}

func (s *listExpiredReplayRepoSpy) ListExpired(_ context.Context, createdBefore time.Time, statuses []string, conversionStatuses []string, limit uint32) ([]domainmedia.ReplaySession, error) {
	s.createdBefore = createdBefore
	s.statuses = append([]string(nil), statuses...)
	s.conversionStatuses = append([]string(nil), conversionStatuses...)
	s.limit = limit
	return s.items, s.err
}

func TestListExpiredUseCase_RequiresRepo(t *testing.T) {
	_, err := (ListExpiredUseCase{}).Execute(context.Background(), ListExpiredInput{CreatedBefore: time.Now()})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListExpiredUseCase_RequiresCreatedBefore(t *testing.T) {
	_, err := (ListExpiredUseCase{Repo: &listExpiredReplayRepoSpy{}}).Execute(context.Background(), ListExpiredInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListExpiredUseCase_NormalizesTimeAndDelegates(t *testing.T) {
	repo := &listExpiredReplayRepoSpy{items: []domainmedia.ReplaySession{{ID: 1}}}
	createdBefore := time.Date(2026, 3, 14, 10, 0, 0, 0, time.FixedZone("x", -3*3600))

	items, err := (ListExpiredUseCase{Repo: repo}).Execute(context.Background(), ListExpiredInput{
		CreatedBefore:      createdBefore,
		Statuses:           []string{"completed"},
		ConversionStatuses: []string{"completed"},
		Limit:              12,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("items=%+v", items)
	}
	if !repo.createdBefore.Equal(createdBefore.UTC()) || repo.limit != 12 {
		t.Fatalf("createdBefore=%v limit=%d", repo.createdBefore, repo.limit)
	}
}
