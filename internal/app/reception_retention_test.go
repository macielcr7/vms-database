package app

import (
	"context"
	"testing"
	"time"
)

type testReceptionPurge func(context.Context, time.Time) (int64, error)

func (p testReceptionPurge) PurgeVideoReception(ctx context.Context, cutoff time.Time) (int64, error) {
	return p(ctx, cutoff)
}

func TestReceptionRetention(t *testing.T) {
	now := time.Date(2026, 12, 5, 11, 28, 0, 0, time.FixedZone("test", -7200))
	store := testReceptionPurge(func(ctx context.Context, cutoff time.Time) (int64, error) {
		if _, ok := ctx.Deadline(); !ok || cutoff.Location() != time.UTC || now.Sub(cutoff) != 30*24*time.Hour {
			t.Fatal("unbounded purge or wrong cutoff", cutoff)
		}
		return 13, nil
	})
	n, err := purgeReception(context.Background(), store, now)
	if err != nil || n != 13 {
		t.Fatal(n, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runReceptionRetention(ctx, store)
}
