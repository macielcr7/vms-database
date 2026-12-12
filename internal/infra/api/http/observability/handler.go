package observability

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// ReadinessTimeout leaves time to return the result within the one-second Kubernetes probe.
const ReadinessTimeout = 750 * time.Millisecond

type databasePinger interface {
	PingContext(ctx context.Context) error
}

func NewHandler(metricsHandler http.Handler, db databasePinger, extras ...func(*http.ServeMux)) (http.Handler, error) {
	if metricsHandler == nil {
		return nil, fmt.Errorf("metrics handler is required")
	}
	if db == nil {
		return nil, fmt.Errorf("database pinger is required")
	}

	mux := http.NewServeMux()
	mux.Handle("/metrics", metricsHandler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), ReadinessTimeout)
		defer cancel()
		if err := db.PingContext(ctx); err != nil || ctx.Err() != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	for _, register := range extras {
		if register != nil {
			register(mux)
		}
	}

	return mux, nil
}
