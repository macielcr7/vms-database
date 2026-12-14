package system

import (
	"testing"
	"time"
)

func TestVideoAlertReferenceByProfileAndMode(t *testing.T) {
	var s VideoAlertState
	at := time.Now().UTC()
	observe := func(profile, mode string, fps float64, bitrate uint32, reason string) {
		t.Helper()
		at = at.Add(10 * time.Second)
		q := VideoQuality{State: VideoOK, WindowMS: 10000, Profile: profile, Mode: mode, FPS: fps, BitrateKbps: bitrate}
		got := s.Observe(q, at)
		if got.Reason != reason {
			t.Fatalf("profile=%s mode=%s fps=%v got=%+v want=%s", profile, mode, fps, got, reason)
		}
	}
	for range 3 {
		observe("main", "tcp", 25, 1000, "")
	}
	for range 3 {
		observe("main", "tcp", 25, 0, "")
	}
	for range 3 {
		observe("sub", "tcp", 3, 40, "")
	}
	for range 3 {
		observe("sub", "tcp", 1, 40, "")
	}
	for range 3 {
		observe("main", "mjpeg", 4, 100, "")
	}
	for range 3 {
		observe("sub", "mjpeg", 2, 20, "")
	}
	for range 2 {
		observe("main", "tcp", 9, 1000, "")
	}
	observe("main", "tcp", 9, 1000, VideoSlow)
	if s.MainTCP.FPS != 25 {
		t.Fatal("low FPS contaminated the healthy baseline")
	}
	at = at.Add(time.Minute)
	for range 2 {
		at = at.Add(10 * time.Second)
		got := s.Observe(VideoQuality{State: VideoOK, WindowMS: 10000, Profile: "main", Mode: "tcp", FPS: 9}, at)
		if got.Recovered || got.Reason != "" {
			t.Fatalf("resuming with the same low FPS did not restart the streak safely: %+v", got)
		}
	}
	s.Observe(VideoQuality{State: VideoOK, WindowMS: 10000, Profile: "main", Mode: "tcp", FPS: 5}, at.Add(24*time.Hour+time.Second))
	if s.MainTCP.FPS != 5 || s.MainTCP.Samples != 1 || s.Slow != 0 || s.SubMJPEG.Samples != 0 {
		t.Fatalf("expired baseline was retained: %+v", s)
	}
}

func TestVideoAlertHysteresisAndInactivity(t *testing.T) {
	var s VideoAlertState
	at := time.Now().UTC()
	q := VideoQuality{State: VideoAbsent, Profile: "sub", Mode: "tcp", WindowMS: 10000}
	if got := s.Observe(q, at); got.Reason != "" {
		t.Fatal(got)
	}
	for _, age := range []time.Duration{-time.Second, 0, 31 * time.Second} {
		if got := s.Observe(q, at.Add(age)); got.Reason != "" {
			t.Fatalf("stale or discontinuous window counted: %+v", got)
		}
	}
	at = at.Add(61 * time.Second)
	q.State, q.FPS = VideoFrozen, 3
	if got := s.Observe(q, at); got.Reason != VideoFrozen || got.Severity != AlertSeverityHigh {
		t.Fatal(got)
	}
	for range 512 {
		at = at.Add(10 * time.Second)
		if got := s.Observe(q, at); got.Reason != "" || got.Recovered || s.Unavailable != 2 {
			t.Fatalf("continuous failure repeated or overflowed: %+v", got)
		}
	}
	q.State, q.FPS = VideoOK, 10
	for i, dropped := range []uint64{0, 1, 0, 0, 0, 2, 3, 1, 4} {
		q.DroppedPackets = dropped
		at = at.Add(10 * time.Second)
		got := s.Observe(q, at)
		if got.Recovered != (i == 3) || (got.Reason == VideoLoss) != (i == 7) {
			t.Fatalf("window %d: %+v", i, got)
		}
	}
}
