package live_stream_session

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCountActiveByCameraUseCase_ValidatesInput(t *testing.T) {
	uc := CountActiveByCameraUseCase{Repo: fakeRepo{}, Clock: fakeClock{now: time.Now().UTC()}}
	_, err := uc.Execute(context.Background(), CountActiveByCameraInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestCountActiveByCameraUseCase_UsesClockNowUTC(t *testing.T) {
	now := time.Date(2026, 3, 14, 12, 30, 0, 0, time.FixedZone("x", -3*3600))
	uc := CountActiveByCameraUseCase{
		Repo: fakeRepo{
			countActiveByCamera: func(_ context.Context, cameraID uint64, current time.Time) (uint32, error) {
				if cameraID != 22 {
					t.Fatalf("cameraID=%d", cameraID)
				}
				if !current.Equal(now.UTC()) {
					t.Fatalf("now=%v want %v", current, now.UTC())
				}
				return 3, nil
			},
		},
		Clock: fakeClock{now: now},
	}

	out, err := uc.Execute(context.Background(), CountActiveByCameraInput{CameraID: 22})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if out != 3 {
		t.Fatalf("out=%d want 3", out)
	}
}
