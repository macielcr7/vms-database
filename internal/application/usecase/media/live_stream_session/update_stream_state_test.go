package live_stream_session

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

func TestUpdateStreamStateUseCase_Execute_ValidatesInput(t *testing.T) {
	uc := UpdateStreamStateUseCase{Repo: fakeRepo{}, Clock: fakeClock{now: time.Now().UTC()}}
	_, err := uc.Execute(context.Background(), UpdateStreamStateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUpdateStreamStateUseCase_Execute_PersistsState(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	called := false
	uc := UpdateStreamStateUseCase{
		Repo: fakeRepo{
			updateStreamStateFn: func(_ context.Context, sessionID uint64, p portsmedia.LiveStreamSessionStreamStateParams, calledAt time.Time) (domainmedia.LiveStreamSession, error) {
				called = true
				if sessionID != 44 {
					t.Fatalf("sessionID=%d want 44", sessionID)
				}
				if p.RequestedStreamType != "main" || p.EffectiveStreamType != "sub" || p.Reason != "auto_player_oscillation" {
					t.Fatalf("unexpected params: %+v", p)
				}
				if !p.SwitchedAt.Equal(now) || !calledAt.Equal(now) {
					t.Fatalf("switched_at=%v called_at=%v want %v", p.SwitchedAt, calledAt, now)
				}
				return domainmedia.LiveStreamSession{ID: sessionID, RequestedStreamType: p.RequestedStreamType, EffectiveStreamType: p.EffectiveStreamType}, nil
			},
		},
		Clock: fakeClock{now: now},
	}

	out, err := uc.Execute(context.Background(), UpdateStreamStateInput{
		SessionID:           44,
		RequestedStreamType: "main",
		EffectiveStreamType: "sub",
		Reason:              "auto_player_oscillation",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatalf("repo not called")
	}
	if out.ID != 44 {
		t.Fatalf("id=%d want 44", out.ID)
	}
}

func TestUpdateStreamStateUseCase_Execute_UsesProvidedSwitchedAt(t *testing.T) {
	now := time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)
	switchedAt := time.Date(2026, 5, 4, 11, 59, 30, 0, time.FixedZone("BRT", -3*60*60))
	uc := UpdateStreamStateUseCase{
		Repo: fakeRepo{
			updateStreamStateFn: func(_ context.Context, sessionID uint64, p portsmedia.LiveStreamSessionStreamStateParams, calledAt time.Time) (domainmedia.LiveStreamSession, error) {
				if sessionID != 44 {
					t.Fatalf("sessionID=%d want 44", sessionID)
				}
				if !p.SwitchedAt.Equal(switchedAt.UTC()) {
					t.Fatalf("switched_at=%v want %v", p.SwitchedAt, switchedAt.UTC())
				}
				if !calledAt.Equal(now) {
					t.Fatalf("called_at=%v want %v", calledAt, now)
				}
				return domainmedia.LiveStreamSession{ID: sessionID, StreamSwitchedAt: p.SwitchedAt}, nil
			},
		},
		Clock: fakeClock{now: now},
	}

	out, err := uc.Execute(context.Background(), UpdateStreamStateInput{
		SessionID:           44,
		RequestedStreamType: "main",
		EffectiveStreamType: "sub",
		Reason:              "manual",
		SwitchedAt:          switchedAt,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out.StreamSwitchedAt.Equal(switchedAt.UTC()) {
		t.Fatalf("out.StreamSwitchedAt=%v want %v", out.StreamSwitchedAt, switchedAt.UTC())
	}
}
