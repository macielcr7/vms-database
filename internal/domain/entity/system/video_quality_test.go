package system

import (
	"math"
	"testing"
)

func TestVideoQualityValidatesMeasuredFrames(t *testing.T) {
	q := VideoQuality{State: VideoOK, FPS: 0.1, WindowMS: 10000, Mode: "tcp", Profile: "sub"}
	if !q.IsValid() {
		t.Fatal("a real low-bitrate frame can round to zero kbps")
	}
	for _, change := range []func(*VideoQuality){
		func(v *VideoQuality) { v.State = "active" },
		func(v *VideoQuality) { v.State = VideoAbsent },
		func(v *VideoQuality) { v.Mode = "unknown" },
		func(v *VideoQuality) { v.Profile = "third" },
		func(v *VideoQuality) { v.FPS = -1 },
		func(v *VideoQuality) { v.FPS = 0 },
		func(v *VideoQuality) { v.FPS = math.NaN() },
		func(v *VideoQuality) { v.FPS = math.Inf(1) },
		func(v *VideoQuality) { v.WindowMS = 0 },
		func(v *VideoQuality) { v.WindowMS = 90001 },
		func(v *VideoQuality) { v.DroppedPackets = math.MaxUint64 },
	} {
		v := q
		change(&v)
		if v.IsValid() {
			t.Fatalf("accepted malformed sample: %+v", v)
		}
	}
	q.State, q.Mode, q.Profile, q.FPS, q.BitrateKbps = VideoAbsent, "mjpeg", "main", 0, 10
	if !q.IsValid() {
		t.Fatal("non-image bytes may arrive without a valid video frame")
	}
	for _, fps := range []float64{0, 3} {
		q.State, q.FPS = VideoFrozen, fps
		if !q.IsValid() {
			t.Fatal("a camera can freeze partway through a measurement window")
		}
	}
}
