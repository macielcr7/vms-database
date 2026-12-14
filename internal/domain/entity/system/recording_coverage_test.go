package system

import (
	"testing"
	"time"
)

func TestRecordingCoverageIntervals(t *testing.T) {
	start := time.Date(2026, 12, 13, 23, 59, 45, 0, time.UTC)
	at := func(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }
	clip := func(from, to int) CoverageMedia {
		return CoverageMedia{Start: at(from), End: at(to), Duration: at(to).Sub(at(from)), Playable: true}
	}
	gap := func(from, to int) CoverageResult {
		return CoverageResult{GapStart: at(from), GapEnd: at(to), Missing: at(to).Sub(at(from)), Gaps: 1}
	}
	short := clip(-10, 30)
	short.Captured, short.Duration = 19*time.Second, 19*time.Second
	long := clip(0, 12)
	long.Captured, long.Duration = 30*time.Second, 30*time.Second
	failed := clip(0, 30)
	failed.Playable = false
	empty := clip(0, 30)
	empty.Duration = 0

	for _, tc := range []struct {
		name  string
		end   int
		media []CoverageMedia
		want  CoverageResult
	}{
		{"no media", 30, nil, gap(0, 30)},
		{"one second missing", 1, nil, gap(0, 1)},
		{"short occurrence partly missing", 2, []CoverageMedia{clip(0, 1)}, gap(1, 2)},
		{"half open boundaries", 30, []CoverageMedia{clip(-15, 0), clip(30, 35)}, gap(0, 30)},
		{"unavailable files", 30, []CoverageMedia{failed, empty}, gap(0, 30)},
		{"invalid ranges", 30, []CoverageMedia{clip(1, 1), clip(6, 4)}, gap(0, 30)},
		{"overnight union", 30, []CoverageMedia{clip(20, 40), clip(5, 20), clip(-8, 8), clip(6, 9), clip(5, 20)}, CoverageResult{}},
		{"clipped full file", 30, []CoverageMedia{clip(-30, 90)}, CoverageResult{}},
		{"initial delay", 30, []CoverageMedia{clip(6, 33)}, gap(0, 6)},
		{"clipped measured end", 30, []CoverageMedia{short}, gap(9, 30)},
		{"never extend past declared end", 30, []CoverageMedia{long}, gap(12, 30)},
		{"two-second edges", 30, []CoverageMedia{clip(2, 11), clip(13, 28)}, CoverageResult{}},
		{"gap greater than margin", 30, []CoverageMedia{clip(2, 10), clip(13, 30)}, gap(10, 13)},
		{"first and total across midnight", 30, []CoverageMedia{clip(16, 25), clip(3, 10)},
			CoverageResult{GapStart: at(0), GapEnd: at(3), Missing: 14 * time.Second, Gaps: 3}},
		{"invalid window", 0, nil, CoverageResult{Uncertain: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := append([]CoverageMedia(nil), tc.media...)
			if got := EvaluateRecordingCoverage(start, at(tc.end), tc.media); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			for i := range before {
				if before[i] != tc.media[i] {
					t.Fatal("input catalog changed")
				}
			}
		})
	}
}

func TestRecordingCoverageDurationEvidence(t *testing.T) {
	start := time.Date(2026, 12, 13, 3, 29, 55, 0, time.UTC)
	middle := start.Add(15 * time.Second)
	end := start.Add(30 * time.Second)
	first := CoverageMedia{Start: start, End: middle, Duration: 15 * time.Second, Playable: true}
	second := CoverageMedia{Start: middle, End: end, Duration: 15 * time.Second, Playable: true}
	legacy := first
	legacy.Duration = 9040 * time.Millisecond
	uncertain := CoverageResult{Uncertain: true}

	for _, tc := range []struct {
		name  string
		media []CoverageMedia
		want  CoverageResult
	}{
		{"wrong cadence does not locate a gap", []CoverageMedia{legacy, second}, uncertain},
		{"valid replacement", []CoverageMedia{legacy, first, second}, CoverageResult{}},
		{"uncertain first and absent second", []CoverageMedia{legacy},
			CoverageResult{GapStart: middle, GapEnd: end, Missing: 15 * time.Second, Gaps: 1, Uncertain: true}},
		{"two seconds inclusive", []CoverageMedia{{Start: start, End: middle, Duration: 13 * time.Second, Playable: true}, second}, CoverageResult{}},
		{"ten percent inclusive", []CoverageMedia{{Start: start, End: end, Duration: 33 * time.Second, Playable: true}}, CoverageResult{}},
		{"too long", []CoverageMedia{{Start: start, End: end, Duration: 33*time.Second + time.Millisecond, Playable: true}}, uncertain},
		{"measured capture is the reference", []CoverageMedia{{Start: start, End: end, Captured: 15 * time.Second, Duration: 30 * time.Second, Playable: true}, second}, uncertain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EvaluateRecordingCoverage(start, end, tc.media); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
