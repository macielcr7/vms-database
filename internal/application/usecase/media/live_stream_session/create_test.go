package live_stream_session

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

func TestCreateUseCase_Execute_ValidatesInput(t *testing.T) {
	uc := CreateUseCase{Repo: fakeRepo{}, Clock: fakeClock{now: time.Now().UTC()}}
	_, err := uc.Execute(context.Background(), CreateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCreateUseCase_Execute_MapsTTLToExpiresAt(t *testing.T) {
	now := time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	called := false

	uc := CreateUseCase{
		Repo: fakeRepo{
			createFn: func(_ context.Context, p portsmedia.LiveStreamSessionCreateParams) (domainmedia.LiveStreamSession, error) {
				called = true
				if !p.ExpiresAt.Equal(now.Add(90 * time.Second)) {
					t.Fatalf("expires_at=%v want %v", p.ExpiresAt, now.Add(90*time.Second))
				}
				if p.StreamID != "camera-1" {
					t.Fatalf("stream_id=%q", p.StreamID)
				}
				return domainmedia.LiveStreamSession{ID: 1}, nil
			},
		},
		Clock: fakeClock{now: now},
	}

	out, err := uc.Execute(context.Background(), CreateInput{
		DvrID:      1,
		CameraID:   2,
		UserID:     3,
		StreamID:   " camera-1 ",
		TTLSeconds: 90,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatalf("repo not called")
	}
	if out.ID != 1 {
		t.Fatalf("id=%d want 1", out.ID)
	}
}
