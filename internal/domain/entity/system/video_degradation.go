package system

import (
	"fmt"
	"math"
	"time"
)

const (
	VideoDegraded = "VIDEO_DEGRADED"
	VideoLoss     = "dropped_packets"
	VideoSlow     = "low_fps"
)

// FPSReference learns only from valid, loss-free windows of one profile and mode.
type FPSReference struct {
	FPS     float64
	Samples uint8
}

func (r *FPSReference) learn(fps float64) {
	if r.Samples < 3 {
		// Start conservatively so one startup burst cannot establish a high floor.
		if r.Samples == 0 || fps < r.FPS {
			r.FPS = fps
		}
		r.Samples++
		return
	}
	// Bound the effect of a burst on the moving average.
	r.FPS += (math.Min(fps, 1.5*r.FPS) - r.FPS) / 8
}

// VideoAlertState is a bounded per-camera detector. The four independent
// references prevent comparisons between main, sub, TCP and MJPEG streams.
type VideoAlertState struct {
	ObservedAt                           time.Time
	Profile, Mode                        string
	Unavailable, Loss, Slow, Healthy     uint8
	MainTCP, MainMJPEG, SubTCP, SubMJPEG FPSReference
}

func (s *VideoAlertState) reference() *FPSReference {
	switch {
	case s.Profile == "main" && s.Mode == "tcp":
		return &s.MainTCP
	case s.Profile == "main":
		return &s.MainMJPEG
	case s.Mode == "tcp":
		return &s.SubTCP
	default:
		return &s.SubMJPEG
	}
}

// RelearnFPS lets an operator accept a changed camera rate. Keep saturated
// no-video and loss counters so a manual closure does not cause a repeat storm.
func (s *VideoAlertState) RelearnFPS() {
	s.MainTCP, s.MainMJPEG = FPSReference{}, FPSReference{}
	s.SubTCP, s.SubMJPEG = FPSReference{}, FPSReference{}
	s.Slow, s.Healthy = 0, 0
}

type VideoAlertTransition struct {
	Reason    string
	Severity  AlertSeverity
	Recovered bool
}

// Message is also consumed by the operator UI. Keep reason tokens stable.
func (t VideoAlertTransition) Message(q VideoQuality) string {
	return fmt.Sprintf("reason=%s profile=%s mode=%s", t.Reason, q.Profile, q.Mode)
}

// Observe returns only threshold crossings. No timer can open or close an
// incident while a stream is idle. The next observation restarts the streak.
func (s *VideoAlertState) Observe(q VideoQuality, at time.Time) VideoAlertTransition {
	if !q.IsValid() || !at.After(s.ObservedAt) {
		return VideoAlertTransition{}
	}
	// Keep a trained reference across brief pauses so the same low rate on
	// resumption cannot falsely qualify as healthy. Retire stale references
	// after a day without live quality observations.
	if at.Sub(s.ObservedAt) > 24*time.Hour {
		s.RelearnFPS()
	}
	if at.Sub(s.ObservedAt) > 30*time.Second || s.Profile != q.Profile || s.Mode != q.Mode {
		s.Unavailable, s.Loss, s.Slow, s.Healthy = 0, 0, 0, 0
	}
	s.Profile, s.Mode, s.ObservedAt = q.Profile, q.Mode, at
	ref := s.reference()
	valid := q.State == VideoOK
	slow := valid && ref.Samples >= 3 && ref.FPS >= 5 && q.FPS < ref.FPS*0.4
	healthy := valid && !slow && q.DroppedPackets == 0
	if healthy {
		ref.learn(q.FPS)
	}
	unavailable := crossed(&s.Unavailable, !valid, 2)
	loss := crossed(&s.Loss, valid && q.DroppedPackets > 0, 3)
	lowFPS := crossed(&s.Slow, slow, 3)
	recovered := crossed(&s.Healthy, healthy, 2)
	switch {
	case unavailable:
		return VideoAlertTransition{Reason: q.State, Severity: AlertSeverityHigh}
	case loss:
		return VideoAlertTransition{Reason: VideoLoss, Severity: AlertSeverityMedium}
	case lowFPS:
		return VideoAlertTransition{Reason: VideoSlow, Severity: AlertSeverityMedium}
	default:
		return VideoAlertTransition{Recovered: recovered}
	}
}

func crossed(count *uint8, matches bool, threshold uint8) bool {
	if !matches {
		*count = 0
		return false
	}
	if *count >= threshold {
		return false
	}
	(*count)++
	return *count == threshold
}
