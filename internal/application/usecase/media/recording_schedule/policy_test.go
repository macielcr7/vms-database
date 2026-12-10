package recording_schedule

import (
	"testing"
	"time"
)

func TestCalculateNextRun(t *testing.T) {
	now := time.Date(2026, 3, 31, 10, 0, 0, 0, time.UTC)

	got, err := calculateNextRun(now, "18:30:00", []uint32{2, 4})
	if err != nil {
		t.Fatalf("calculateNextRun error: %v", err)
	}

	want := time.Date(2026, 3, 31, 18, 30, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got=%v want=%v", got, want)
	}
}
