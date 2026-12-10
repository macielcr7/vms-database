package lease

import (
	"context"
	"testing"
	"time"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeLeaseRepo struct {
	getFn   func(context.Context, uint64) (domainlease.DvrEngineLease, error)
	countFn func(context.Context) ([]portslease.OwnerCount, error)
}

func (f fakeLeaseRepo) AcquireOrRenew(context.Context, portslease.AcquireOrRenewParams) (portslease.AcquireOrRenewOutput, error) {
	return portslease.AcquireOrRenewOutput{}, nil
}

func (f fakeLeaseRepo) Release(context.Context, portslease.ReleaseParams) (portslease.ReleaseOutput, error) {
	return portslease.ReleaseOutput{}, nil
}

func (f fakeLeaseRepo) Get(ctx context.Context, dvrID uint64) (domainlease.DvrEngineLease, error) {
	if f.getFn != nil {
		return f.getFn(ctx, dvrID)
	}
	return domainlease.DvrEngineLease{}, nil
}

func (f fakeLeaseRepo) CountActiveByOwner(ctx context.Context) ([]portslease.OwnerCount, error) {
	if f.countFn != nil {
		return f.countFn(ctx)
	}
	return nil, nil
}

func TestLeaseHandler_AcquireOrRenew_ValidatesNilRequest(t *testing.T) {
	h := NewLeaseHandler(fakeLeaseRepo{})
	_, err := h.AcquireOrRenewDvrLease(context.Background(), nil)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v", status.Code(err))
	}
}

func TestLeaseHandler_GetDvrLease_MapsNotFound(t *testing.T) {
	h := NewLeaseHandler(fakeLeaseRepo{
		getFn: func(context.Context, uint64) (domainlease.DvrEngineLease, error) {
			return domainlease.DvrEngineLease{}, portscommon.ErrNotFound
		},
	})

	_, err := h.GetDvrLease(context.Background(), &leasepb.GetDvrLeaseRequest{DvrId: 10})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code=%v", status.Code(err))
	}
}

func TestLeaseHandler_GetDvrLease_UsesDatabaseObservation(t *testing.T) {
	observedAt := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	h := NewLeaseHandler(fakeLeaseRepo{
		getFn: func(context.Context, uint64) (domainlease.DvrEngineLease, error) {
			return domainlease.DvrEngineLease{
				DvrID:           10,
				OwnerEngineID:   "engine-a",
				OwnerInstanceID: "boot-a",
				ObservedAt:      observedAt,
				LeaseExpiresAt:  observedAt.Add(9*time.Second + time.Millisecond),
			}, nil
		},
	})

	resp, err := h.GetDvrLease(t.Context(), &leasepb.GetDvrLeaseRequest{DvrId: 10})
	if err != nil {
		t.Fatal(err)
	}
	item := resp.GetLease()
	if item.GetExpired() || item.GetRemainingTtlSeconds() != 10 || item.GetOwnerInstanceId() != "boot-a" {
		t.Fatalf("lease=%v", item)
	}
}

func TestLeaseHandler_CountActiveDvrLeasesByOwner_MapsResponse(t *testing.T) {
	h := NewLeaseHandler(fakeLeaseRepo{
		countFn: func(context.Context) ([]portslease.OwnerCount, error) {
			return []portslease.OwnerCount{{
				OwnerEngineID:  "engine-a",
				OwnerAddr:      "engine-a:50052",
				ActiveDvrCount: 3,
			}}, nil
		},
	})

	resp, err := h.CountActiveDvrLeasesByOwner(context.Background(), &leasepb.CountActiveDvrLeasesByOwnerRequest{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(resp.GetCounts()) != 1 {
		t.Fatalf("counts=%d", len(resp.GetCounts()))
	}
	if resp.GetCounts()[0].GetOwnerEngineId() != "engine-a" || resp.GetCounts()[0].GetActiveDvrCount() != 3 {
		t.Fatalf("count=%+v", resp.GetCounts()[0])
	}
}

var _ portslease.DvrEngineLeaseRepository = fakeLeaseRepo{}
