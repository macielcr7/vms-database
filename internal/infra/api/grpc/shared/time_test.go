package shared

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestFromTimestamp(t *testing.T) {
	if got := FromTimestamp(nil); !got.IsZero() {
		t.Fatalf("FromTimestamp(nil)=%v, want zero", got)
	}

	now := time.Date(2026, 2, 7, 10, 0, 0, 0, time.UTC)
	if got := FromTimestamp(timestamppb.New(now)); !got.Equal(now) {
		t.Fatalf("FromTimestamp(now)=%v, want %v", got, now)
	}
}

func TestToTimestamp(t *testing.T) {
	if got := ToTimestamp(time.Time{}); got != nil {
		t.Fatalf("ToTimestamp(zero)=%v, want nil", got)
	}
	now := time.Date(2026, 2, 7, 10, 0, 0, 0, time.UTC)
	if got := ToTimestamp(now); got == nil || !got.AsTime().UTC().Equal(now) {
		t.Fatalf("ToTimestamp(now) mismatch")
	}
}
