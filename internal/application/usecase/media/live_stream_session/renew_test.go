package live_stream_session

import (
	"context"
	"testing"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

func TestRenewUseCase_Execute_ValidatesInput(t *testing.T) {
	uc := RenewUseCase{Repo: fakeRepo{}}
	_, err := uc.Execute(context.Background(), RenewInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestRenewUseCase_Execute_PassesTTL(t *testing.T) {
	streamID := " stream-2 "
	called := false

	uc := RenewUseCase{
		Repo: fakeRepo{
			renewFn: func(_ context.Context, sessionID uint64, p portsmedia.LiveStreamSessionRenewParams) (domainmedia.LiveStreamSession, error) {
				called = true
				if sessionID != 10 {
					t.Fatalf("session_id=%d want 10", sessionID)
				}
				if p.StreamID == nil || *p.StreamID != "stream-2" {
					t.Fatalf("stream_id=%v want stream-2", p.StreamID)
				}
				if p.TTLSeconds != 90 {
					t.Fatalf("ttl_seconds=%v want 90", p.TTLSeconds)
				}
				return domainmedia.LiveStreamSession{ID: sessionID}, nil
			},
		},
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
