package live_stream_session

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

func TestListExpiredUseCase_Execute(t *testing.T) {
	now := time.Date(2026, 3, 9, 10, 0, 0, 0, time.UTC)
	called := false

	uc := ListExpiredUseCase{
		Repo: fakeRepo{
			listExpiredFn: func(_ context.Context, receivedNow time.Time, condominiumID uint64, limit uint32) ([]domainmedia.LiveStreamSession, error) {
				called = true
				if !receivedNow.Equal(now) {
					t.Fatalf("now=%v want %v", receivedNow, now)
				}
				if limit != 25 {
					t.Fatalf("limit=%d want 25", limit)
				}
				if condominiumID != 9 {
					t.Fatalf("condominium_id=%d want 9", condominiumID)
				}
				return []domainmedia.LiveStreamSession{{ID: 7}}, nil
			},
		},
		Clock: fakeClock{now: now},
	}

	items, err := uc.Execute(context.Background(), ListExpiredInput{CondominiumID: 9, Limit: 25})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !called {
		t.Fatalf("expected repo call")
	}
	if len(items) != 1 || items[0].ID != 7 {
		t.Fatalf("unexpected items=%v", items)
	}
}
