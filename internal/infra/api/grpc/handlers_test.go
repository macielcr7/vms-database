package grpc

import (
	"testing"
)

func TestNewHandlers(t *testing.T) {
	h := NewHandlers(Deps{}, nil, nil, nil, nil, nil)
	if h == nil {
		t.Fatalf("handlers is nil")
	}
	if h.core == nil || h.catalog == nil || h.iam == nil || h.idempotency == nil || h.media == nil || h.auth == nil || h.engine == nil {
		t.Fatalf("expected all handlers to be non-nil")
	}
}
