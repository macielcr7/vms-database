package replay

import (
	"context"
	"errors"
	"testing"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type listPendingReplayRepoSpy struct {
	fakeReplayRepo
	conversionStatuses []string
	limit              uint32
	items              []domainmedia.ReplaySession
	err                error
}

func (s *listPendingReplayRepoSpy) ListPendingConversion(_ context.Context, conversionStatuses []string, limit uint32) ([]domainmedia.ReplaySession, error) {
	s.conversionStatuses = append([]string(nil), conversionStatuses...)
	s.limit = limit
	return s.items, s.err
}

func TestListPendingConversionUseCase_RequiresRepo(t *testing.T) {
	_, err := (ListPendingConversionUseCase{}).Execute(context.Background(), ListPendingConversionInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListPendingConversionUseCase_DelegatesToRepository(t *testing.T) {
	repo := &listPendingReplayRepoSpy{items: []domainmedia.ReplaySession{{ID: 7}}}

	items, err := (ListPendingConversionUseCase{Repo: repo}).Execute(context.Background(), ListPendingConversionInput{
		ConversionStatuses: []string{"pending", "queued"},
		Limit:              20,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ID != 7 {
		t.Fatalf("items=%+v", items)
	}
	if repo.limit != 20 || len(repo.conversionStatuses) != 2 {
		t.Fatalf("limit=%d conversionStatuses=%v", repo.limit, repo.conversionStatuses)
	}
}
