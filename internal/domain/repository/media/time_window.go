package media

import "time"

// TimeWindow restricts a listing to media overlapping [From, To) for one camera.
// A nil window preserves unfiltered listings.
type TimeWindow struct {
	From time.Time
	To   time.Time
}

func (w *TimeWindow) ValidFor(cameraID uint64) bool {
	return w == nil || (cameraID != 0 && !w.From.IsZero() && !w.To.IsZero() &&
		w.From.Before(w.To) && w.To.Sub(w.From) <= 24*time.Hour)
}

// WholeSecondBounds preserves the strict overlap comparisons on start and
// end columns with second precision, even for sub-microsecond request bounds.
func (w TimeWindow) WholeSecondBounds() (from, to time.Time) {
	from = w.From.UTC().Truncate(time.Second)
	to = w.To.UTC().Truncate(time.Second)
	if to.Before(w.To) {
		to = to.Add(time.Second)
	}
	return from, to
}
