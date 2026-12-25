package system

import "time"

const (
	// WebRTCPacketLoss identifies browser-side loss independently of VIDEO_DEGRADED.
	WebRTCPacketLoss  = "WEBRTC_PACKET_LOSS"
	ReceptionSource   = "vms-admin-ui"
	MaxReceptionBatch = 64
	MaxReceptionAge   = 45 * time.Second
)

// ReceptionSample contains non-overlapping inbound video packet deltas.
// Identity, ownership and the effective stream profile are verified at the session.
type ReceptionSample struct {
	SessionID, CameraID        uint64
	Profile                    string
	Received, Lost, DurationMS uint32
	ObservedAt                 time.Time
}

// ValidAt bounds input before any database work. A short allowance covers clock skew.
func (s ReceptionSample) ValidAt(now time.Time) bool {
	total := uint64(s.Received) + uint64(s.Lost)
	return s.SessionID > 0 && s.CameraID > 0 && (s.Profile == "main" || s.Profile == "sub") &&
		s.DurationMS >= 4000 && s.DurationMS <= 20000 && total >= 100 && total <= 1000000 &&
		!s.ObservedAt.IsZero() && !s.ObservedAt.After(now.Add(5*time.Second)) &&
		now.Sub(s.ObservedAt) <= MaxReceptionAge
}

// LossWindow uses integer arithmetic at the 2% boundary.
func (s ReceptionSample) LossWindow() bool {
	return uint64(s.Lost)*100 >= (uint64(s.Received)+uint64(s.Lost))*2
}

// ReceptionState is persisted per live session, never shared by different viewers.
type ReceptionState struct {
	ObservedAt      time.Time
	Profile         string
	Losses, Healthy uint8
	Degraded        bool
}

// Observe rejects replays and overlapping deltas. The end time is captured at
// delivery to the browser, so tolerate up to one second of callback jitter.
// Each new pair of losses requests a camera-level check. Another viewer may
// have resolved the alert while this session's degraded flag was stale.
func (s *ReceptionState) Observe(sample ReceptionSample) (accepted, checkOpen, recovered bool) {
	gap := sample.ObservedAt.Sub(s.ObservedAt)
	if !s.ObservedAt.IsZero() && gap < time.Duration(sample.DurationMS)*time.Millisecond-time.Second {
		return false, false, false
	}
	if gap > 30*time.Second || sample.Profile != s.Profile {
		s.Losses, s.Healthy = 0, 0
	}
	s.Profile, s.ObservedAt = sample.Profile, sample.ObservedAt
	switch {
	case sample.LossWindow():
		s.Healthy = 0
		if s.Losses < 2 {
			s.Losses++
			if s.Losses == 2 {
				s.Degraded = true
				checkOpen = true
			}
		}
	case uint64(sample.Lost)*200 <= uint64(sample.Received)+uint64(sample.Lost):
		s.Losses = 0
		if s.Healthy < 3 {
			s.Healthy++
		}
		if s.Healthy == 3 && s.Degraded {
			s.Degraded = false
			recovered = true
		}
	default:
		s.Losses, s.Healthy = 0, 0
	}
	return true, checkOpen, recovered
}

// ReceptionResult carries committed transitions to notification handlers.
type ReceptionResult struct {
	Accepted         uint32
	Opened, Resolved []Alert
}

// ReceptionHour retains sums so percentages can be weighted by packet count.
type ReceptionHour struct {
	HourStart, LastObservedAt            time.Time
	Profile                              string
	Windows, Received, Lost, LossWindows uint64
}

// ReceptionHistory is scoped to one camera.
type ReceptionHistory struct {
	Items     []ReceptionHour
	AlertOpen bool
}
