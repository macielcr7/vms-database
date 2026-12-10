package grpc

import (
	"context"
	"testing"

	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestUnaryCorrelationInterceptor_SetsContextValue(t *testing.T) {
	interceptor := UnaryCorrelationInterceptor()

	md := metadata.Pairs("x-correlation-id", "abc-123")
	ctx := metadata.NewIncomingContext(context.Background(), md)

	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/x"}, func(ctx context.Context, req any) (any, error) {
		if got := CorrelationIDFromContext(ctx); got != "abc-123" {
			t.Fatalf("CorrelationIDFromContext=%q, want %q", got, "abc-123")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

func TestUnaryCorrelationInterceptor_EmptyWhenMissing(t *testing.T) {
	interceptor := UnaryCorrelationInterceptor()
	ctx := context.Background()

	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/x"}, func(ctx context.Context, req any) (any, error) {
		if got := CorrelationIDFromContext(ctx); got != "" {
			t.Fatalf("CorrelationIDFromContext=%q, want empty", got)
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
}

type captureHandler struct {
	records []captureRecord
}

type captureRecord struct {
	message string
	level   slog.Level
	attrs   map[string]any
}

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	rec := captureRecord{
		message: r.Message,
		level:   r.Level,
		attrs:   map[string]any{},
	}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.Any()
		return true
	})
	h.records = append(h.records, rec)
	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *captureHandler) WithGroup(string) slog.Handler      { return h }

func TestUnaryLoggingInterceptor_LogsMethodAndCorrelationID(t *testing.T) {
	h := &captureHandler{}
	logger := slog.New(h)

	interceptor := UnaryLoggingInterceptor(logger)

	md := metadata.Pairs("x-correlation-id", "abc-123")
	ctx := metadata.NewIncomingContext(context.Background(), md)
	ctx = context.WithValue(ctx, correlationIDKey, "abc-123")

	_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/svc/method"}, func(ctx context.Context, req any) (any, error) {
		return "ok", nil
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if len(h.records) != 1 {
		t.Fatalf("records=%d, want 1", len(h.records))
	}
	rec := h.records[0]
	if rec.message != "grpc request" {
		t.Fatalf("message=%q, want %q", rec.message, "grpc request")
	}
	if rec.attrs["grpc_method"] != "/svc/method" {
		t.Fatalf("grpc_method=%v, want %v", rec.attrs["grpc_method"], "/svc/method")
	}
	if rec.attrs["grpc_code"] != "OK" {
		t.Fatalf("grpc_code=%v, want %v", rec.attrs["grpc_code"], "OK")
	}
	if rec.attrs["correlation_id"] != "abc-123" {
		t.Fatalf("correlation_id=%v, want %v", rec.attrs["correlation_id"], "abc-123")
	}
}

func TestUnaryLoggingInterceptor_LogsErrorCode(t *testing.T) {
	h := &captureHandler{}
	logger := slog.New(h)

	interceptor := UnaryLoggingInterceptor(logger)

	_, err := interceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/method"}, func(ctx context.Context, req any) (any, error) {
		return nil, status.Error(codes.NotFound, "nope")
	})
	if err == nil {
		t.Fatalf("expected err, got nil")
	}

	if len(h.records) != 1 {
		t.Fatalf("records=%d, want 1", len(h.records))
	}
	if h.records[0].attrs["grpc_code"] != codes.NotFound.String() {
		t.Fatalf("grpc_code=%v, want %v", h.records[0].attrs["grpc_code"], codes.NotFound.String())
	}
}
