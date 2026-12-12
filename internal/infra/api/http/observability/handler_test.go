package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeDatabasePinger func(context.Context) error

func (f fakeDatabasePinger) PingContext(ctx context.Context) error {
	return f(ctx)
}

func TestNewHandler_RequiresMetricsHandler(t *testing.T) {
	_, err := NewHandler(nil, fakeDatabasePinger(func(context.Context) error { return nil }))
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestNewHandler_RequiresDatabase(t *testing.T) {
	_, err := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestHandlerHealthz(t *testing.T) {
	handler, err := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), fakeDatabasePinger(func(context.Context) error {
		t.Fatal("/healthz queried the database")
		return nil
	}))
	if err != nil {
		t.Fatalf("NewHandler() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusOK)
	}
}

func TestHandlerReadyzUnavailable(t *testing.T) {
	handler, err := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), fakeDatabasePinger(func(context.Context) error {
		return errors.New("down")
	}))
	if err != nil {
		t.Fatalf("NewHandler() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestHandlerReadyzTimeout(t *testing.T) {
	handler, err := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), fakeDatabasePinger(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) >= time.Second {
			t.Fatalf("database ping deadline = %v, want a deadline sooner than the probe", deadline)
		}
		<-ctx.Done()
		return ctx.Err()
	}))
	if err != nil {
		t.Fatalf("NewHandler() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestHandlerMetrics(t *testing.T) {
	handler, err := NewHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), fakeDatabasePinger(func(context.Context) error { return nil }))
	if err != nil {
		t.Fatalf("NewHandler() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusNoContent)
	}
}

func TestHandlerExtraRoutes(t *testing.T) {
	handler, err := NewHandler(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
		fakeDatabasePinger(func(context.Context) error { return nil }),
		func(mux *http.ServeMux) {
			mux.HandleFunc("/internal/test", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
			})
		},
	)
	if err != nil {
		t.Fatalf("NewHandler() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/internal/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d, want %d", rec.Code, http.StatusAccepted)
	}
}
