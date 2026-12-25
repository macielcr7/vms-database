package app

import (
	"context"
	"log/slog"
	"time"
)

// ReceptionRetention removes a bounded chunk of expired receiver telemetry.
type ReceptionRetention interface {
	PurgeVideoReception(context.Context, time.Time) (int64, error)
}

// SetReceptionRetention registers the worker before RunContext.
func (a *App) SetReceptionRetention(store ReceptionRetention) { a.receptionRetention = store }

func runReceptionRetention(ctx context.Context, store ReceptionRetention) {
	// Never purge on the report path. Pace chunks to avoid monopolizing the pool.
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-timer.C:
			n, err := purgeReception(ctx, store, now)
			delay := time.Hour
			if err != nil && ctx.Err() == nil {
				slog.Warn("video reception retention failed", "error", err)
				delay = 5 * time.Minute
			} else if n > 0 {
				delay = time.Minute
			}
			timer.Reset(delay)
		}
	}
}

func purgeReception(ctx context.Context, store ReceptionRetention, now time.Time) (int64, error) {
	work, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return store.PurgeVideoReception(work, now.UTC().Add(-30*24*time.Hour))
}
