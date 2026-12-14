package system

import "time"

// AutoRecoveryPolicy limits new requests, not the monitor or work already admitted.
type AutoRecoveryPolicy struct {
	Limit, MaxSeconds uint32
	CameraIDs         []uint64
}

func (p AutoRecoveryPolicy) Valid() bool {
	if p.Limit == 0 {
		return p.MaxSeconds == 0 && len(p.CameraIDs) == 0
	}
	if p.Limit > 16 || p.MaxSeconds == 0 || p.MaxSeconds > 3600 || len(p.CameraIDs) > 256 {
		return false
	}
	seen := make(map[uint64]bool, len(p.CameraIDs))
	for _, id := range p.CameraIDs {
		if id == 0 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (p AutoRecoveryPolicy) Allows(camera uint64) bool {
	if p.Limit == 0 {
		return false
	}
	if len(p.CameraIDs) == 0 {
		return true
	}
	for _, id := range p.CameraIDs {
		if id == camera {
			return true
		}
	}
	return false
}

// WholeSeconds drops fractional boundaries rather than requesting frames
// that belong to adjacent media. Oversized windows require operator review.
func (gap CoverageGap) WholeSeconds() (time.Time, time.Time) {
	start := gap.Start.UTC().Truncate(time.Second)
	if start.Before(gap.Start) {
		start = start.Add(time.Second)
	}
	return start, gap.End.UTC().Truncate(time.Second)
}
