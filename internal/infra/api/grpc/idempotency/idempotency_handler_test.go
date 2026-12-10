package idempotency

import (
	"testing"

	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	idempotencypb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
)

func TestMapAcquireStatus(t *testing.T) {
	cases := []struct {
		in   portsid.AcquireResult
		want idempotencypb.AcquireStatus
	}{
		{portsid.AcquireResultAcquired, idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED},
		{portsid.AcquireResultAlreadyInProgress, idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_IN_PROGRESS},
		{portsid.AcquireResultAlreadyCompleted, idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED},
		{portsid.AcquireResultHashMismatch, idempotencypb.AcquireStatus_ACQUIRE_STATUS_HASH_MISMATCH},
	}

	for _, c := range cases {
		if got := mapAcquireStatus(c.in); got != c.want {
			t.Fatalf("mapAcquireStatus(%q)=%v, want %v", c.in, got, c.want)
		}
	}
}

func TestOwnershipToken_PrefersRequestID(t *testing.T) {
	got := ownershipToken(&commonpb.RequestContext{
		CorrelationId: "corr-1",
		RequestId:     "req-1",
	})
	if got != "req-1" {
		t.Fatalf("ownershipToken()=%q, want req-1", got)
	}
}

func TestOwnershipToken_FallsBackToCorrelationID(t *testing.T) {
	got := ownershipToken(&commonpb.RequestContext{CorrelationId: "corr-2"})
	if got != "corr-2" {
		t.Fatalf("ownershipToken()=%q, want corr-2", got)
	}
}
