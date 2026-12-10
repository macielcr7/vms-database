package live_stream_session

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

func TestRenewUseCase_Execute_ValidatesInput(t *testing.T) {
	uc := RenewUseCase{Repo: fakeRepo{}, Clock: fakeClock{now: time.Now().UTC()}}
	_, err := uc.Execute(context.Background(), RenewInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestRenewUseCase_Execute_MapsTTLToExpiresAt(t *testing.T) {
	now := time.Date(2026, 3, 9, 13, 0, 0, 0, time.UTC)
	streamID := " stream-2 "
	called := false

	uc := RenewUseCase{
		Repo: fakeRepo{
			renewFn: func(_ context.Context, sessionID uint64, p portsmedia.LiveStreamSessionRenewParams, receivedNow time.Time) (domainmedia.LiveStreamSession, error) {
				called = true
				if sessionID != 10 {
					t.Fatalf("session_id=%d want 10", sessionID)
				}
				if !receivedNow.Equal(now) {
					t.Fatalf("now=%v want %v", receivedNow, now)
				}
				if p.StreamID == nil || *p.StreamID != "stream-2" {
					t.Fatalf("stream_id=%v want stream-2", p.StreamID)
				}
				if !p.ExpiresAt.Equal(now.Add(90 * time.Second)) {
					t.Fatalf("expires_at=%v want %v", p.ExpiresAt, now.Add(90*time.Second))
				}
				return domainmedia.LiveStreamSession{ID: sessionID}, nil
			},
		},
		Clock: fakeClock{now: now},
	}

	out, err := uc.Execute(context.Background(), RenewInput{
		SessionID:  10,
		StreamID:   &streamID,
		TTLSeconds: 90,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatalf("repo not called")
	}
	if out.ID != 10 {
		t.Fatalf("id=%d want 10", out.ID)
	}
}
