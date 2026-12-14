package system

import (
	"testing"
	"time"
)

func TestAutoRecoveryPolicy(t *testing.T) {
	var disabled AutoRecoveryPolicy
	if !disabled.Valid() || disabled.Allows(1) {
		t.Fatal("default must be off")
	}
	for _, p := range []AutoRecoveryPolicy{
		{Limit: 17, MaxSeconds: 1}, {Limit: 1}, {Limit: 2, MaxSeconds: 3601}, {MaxSeconds: 60},
		{Limit: 1, MaxSeconds: 60, CameraIDs: []uint64{1, 1}}, {Limit: 1, MaxSeconds: 60, CameraIDs: []uint64{0}},
	} {
		if p.Valid() {
			t.Fatalf("invalid %+v", p)
		}
	}
	p := AutoRecoveryPolicy{Limit: 2, MaxSeconds: 60, CameraIDs: []uint64{1, 3}}
	if !p.Valid() || p.Allows(2) || !p.Allows(3) {
		t.Fatal("camera filter")
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	start, end := (CoverageGap{Start: at.Add(time.Millisecond), End: at.Add(3900 * time.Millisecond)}).WholeSeconds()
	if !start.Equal(at.Add(time.Second)) || !end.Equal(at.Add(3*time.Second)) {
		t.Fatal(start, end)
	}
}
