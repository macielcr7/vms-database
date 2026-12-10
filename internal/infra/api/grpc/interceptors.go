package grpc

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	oteltrace "go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type ctxKey string

const correlationIDKey ctxKey = "correlation_id"

func CorrelationIDFromContext(ctx context.Context) string {
	if v := ctx.Value(correlationIDKey); v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func UnaryCorrelationInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		// Try to read `x-correlation-id` from incoming metadata as a baseline.
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			values := md.Get("x-correlation-id")
			if len(values) > 0 && values[0] != "" {
				ctx = context.WithValue(ctx, correlationIDKey, values[0])
				span := oteltrace.SpanFromContext(ctx)
				if span != nil && span.IsRecording() {
					span.SetAttributes(attribute.String("correlation_id", values[0]))
				}
			}
		}
		return handler(ctx, req)
	}
}

func UnaryLoggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	if logger == nil {
		logger = slog.Default()
	}

	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		code := status.Code(err)
		duration := time.Since(start)

		attrs := []any{
			"grpc_method", info.FullMethod,
			"grpc_code", code.String(),
			"duration_ms", duration.Milliseconds(),
		}
		if cid := CorrelationIDFromContext(ctx); cid != "" {
			attrs = append(attrs, "correlation_id", cid)
		}
		if err != nil && code != codes.OK {
			attrs = append(attrs, "err", err)
		}

		switch code {
		case codes.OK:
			logger.Info("grpc request", attrs...)
		case codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.Unauthenticated, codes.PermissionDenied, codes.FailedPrecondition:
			logger.Warn("grpc request", attrs...)
		default:
			logger.Error("grpc request", attrs...)
		}

		return resp, err
	}
}
