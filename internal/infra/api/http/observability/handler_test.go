package observability

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDatabasePinger struct {
	err error
}

func (f fakeDatabasePinger) PingContext(context.Context) error {
	return f.err
}

func TestNewHandler_RequiresMetricsHandler(t *testing.T) {
	_, err := NewHandler(nil, fakeDatabasePinger{})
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
	handler, err := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), fakeDatabasePinger{})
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
	handler, err := NewHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), fakeDatabasePinger{err: errors.New("down")})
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
	}), fakeDatabasePinger{})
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
		fakeDatabasePinger{},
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
