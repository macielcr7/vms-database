package system

import (
	"sort"
	"time"
)

const (
	CoverageRecoveryStorageUnavailable = "storage_unavailable"
	CoverageRecoveryGlobalCapacity     = "global_capacity"
	CoverageRecoveryDVRBusy            = "dvr_busy"
	CoverageRecoveryDurationLimit      = "duration_limit"
	CoverageRecoveryPendingMedia       = "pending_media"
	CoverageRecoveryOverlap            = "overlap"
	CoverageRecoveryUncertain          = "uncertain"
	CoverageRecoveryExpired            = "expired"
	CoverageRecoveryRequested          = "requested"
	CoverageRecoveryPolicyDisabled     = "policy_disabled"
	CoverageRecoverySchedulerDisabled  = "scheduler_disabled"
	CoverageRecoveryCameraNotAllowed   = "camera_not_allowed"
	CoverageRecoveryConversionDisabled = "conversion_disabled"
)

// CoverageMedia describes a recording or replay on the camera's time axis.
// Captured is zero when the original capture was not measured.
type CoverageMedia struct {
	Start, End         time.Time
	Captured, Duration time.Duration
	Playable           bool
}

// CoverageResult reports the first confirmed gap and totals across all gaps.
// Uncertain means part of the remaining coverage depends on a file whose
// playback duration disagrees with its capture or requested window.
type CoverageResult struct {
	GapStart, GapEnd time.Time
	Missing          time.Duration
	Gaps             int
	Uncertain        bool
}

type coverageSpan struct {
	from, to time.Duration
	verified bool
}

// EvaluateRecordingCoverage compares one scheduled occurrence [start, end)
// with the union of its media. It does not reorder the caller's catalog.
func EvaluateRecordingCoverage(start, end time.Time, media []CoverageMedia) CoverageResult {
	result, _ := RecordingCoverageDetails(start, end, media)
	return result
}

type CoverageGap struct{ Start, End time.Time }

// RecordingCoverageDetails returns every significant interval, in camera time.
func RecordingCoverageDetails(start, end time.Time, media []CoverageMedia) (CoverageResult, []CoverageGap) {
	length := end.Sub(start)
	if length <= 0 {
		return CoverageResult{Uncertain: true}, nil
	}

	spans := make([]coverageSpan, 0, len(media))
	hasDivergence := false
	for _, item := range media {
		if !item.Playable || item.Duration <= 0 || !item.End.After(item.Start) {
			continue
		}
		// Compare the entire file before clipping it to the schedule. Only a
		// measured capture can shorten the known interval on the camera clock.
		reference := item.End.Sub(item.Start)
		stop := item.End
		if item.Captured > 0 {
			if item.Captured < reference {
				stop = item.Start.Add(item.Captured)
			}
			reference = item.Captured
		}
		from := max(time.Duration(0), item.Start.Sub(start))
		to := min(length, stop.Sub(start))
		if from >= to {
			continue
		}
		delta := item.Duration - reference
		tolerance := max(2*time.Second, reference/10)
		verified := delta >= -tolerance && delta <= tolerance
		hasDivergence = hasDivergence || !verified
		spans = append(spans, coverageSpan{from: from, to: to, verified: verified})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].from < spans[j].from })

	// A playback speed error cannot locate missing frames. A second sweep
	// determines whether the suspect files actually add any coverage.
	var gaps []CoverageGap
	result := coverageGaps(start, length, spans, false, &gaps)
	if hasDivergence {
		result.Uncertain = coverageGaps(start, length, spans, true, nil).Missing > result.Missing
	}
	return result, gaps
}

func coverageGaps(start time.Time, length time.Duration, spans []coverageSpan, verifiedOnly bool, gaps *[]CoverageGap) CoverageResult {
	// Ignore small timing residuals without erasing an entire short occurrence.
	margin := min(2*time.Second, length/10)
	var result CoverageResult
	var cursor time.Duration
	addGap := func(until time.Duration) {
		if until-cursor <= margin {
			return
		}
		if gaps != nil {
			*gaps = append(*gaps, CoverageGap{Start: start.Add(cursor), End: start.Add(until)})
		}
		if result.Gaps == 0 {
			result.GapStart = start.Add(cursor)
			result.GapEnd = start.Add(until)
		}
		result.Missing += until - cursor
		result.Gaps++
	}
	for _, span := range spans {
		if verifiedOnly && !span.verified {
			continue
		}
		addGap(span.from)
		cursor = max(cursor, span.to)
	}
	addGap(length)
	return result
}
