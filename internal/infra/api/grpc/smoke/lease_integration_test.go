//go:build integration
// +build integration

package smoke_test

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func newSmokeLeaseClients(t *testing.T) (leasepb.VmsDatabaseLeaseServiceClient, catalogpb.VmsDatabaseCatalogServiceClient) {
	t.Helper()
	addr := strings.TrimSpace(os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:50051"
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial grpc addr=%q: %v", addr, err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if err := waitForServing(conn, 30*time.Second); err != nil {
		t.Fatalf("grpc health not serving: %v", err)
	}

	return leasepb.NewVmsDatabaseLeaseServiceClient(conn), catalogpb.NewVmsDatabaseCatalogServiceClient(conn)
}

func TestSmoke_VmsDatabaseLeaseService(t *testing.T) {
	leaseClient, catalog := newSmokeLeaseClients(t)
	leaseDvrID := createSmokeDvrForLease(t, catalog, "lease-main")

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := leaseClient.AcquireOrRenewDvrLease(ctx, &leasepb.AcquireOrRenewDvrLeaseRequest{
			DvrId:      leaseDvrID,
			EngineId:   "engine-a",
			OwnerAddr:  "vms-engine-0:50052",
			TtlSeconds: 60,
		})
		if err != nil {
			t.Fatalf("AcquireOrRenewDvrLease(acquire): %v", err)
		}
		if out.GetStatus() != leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_ACQUIRED {
			t.Fatalf("AcquireOrRenewDvrLease(acquire): status=%v", out.GetStatus())
		}
		if out.GetLease().GetFencingToken() != 1 {
			t.Fatalf("AcquireOrRenewDvrLease(acquire): fencing_token=%d want 1", out.GetLease().GetFencingToken())
		}

		token := out.GetLease().GetFencingToken()

		renew, err := leaseClient.AcquireOrRenewDvrLease(ctx, &leasepb.AcquireOrRenewDvrLeaseRequest{
			DvrId:                leaseDvrID,
			EngineId:             "engine-a",
			OwnerAddr:            "vms-engine-0:50052",
			TtlSeconds:           60,
			ExpectedFencingToken: &token,
		})
		if err != nil {
			t.Fatalf("AcquireOrRenewDvrLease(renew): %v", err)
		}
		if renew.GetStatus() != leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_RENEWED {
			t.Fatalf("AcquireOrRenewDvrLease(renew): status=%v", renew.GetStatus())
		}
		if renew.GetLease().GetFencingToken() != 1 {
			t.Fatalf("AcquireOrRenewDvrLease(renew): fencing_token=%d want 1", renew.GetLease().GetFencingToken())
		}

		conflict, err := leaseClient.AcquireOrRenewDvrLease(ctx, &leasepb.AcquireOrRenewDvrLeaseRequest{
			DvrId:      leaseDvrID,
			EngineId:   "engine-b",
			OwnerAddr:  "vms-engine-1:50052",
			TtlSeconds: 60,
		})
		if err != nil {
			t.Fatalf("AcquireOrRenewDvrLease(conflict): %v", err)
		}
		if conflict.GetStatus() != leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_OWNED_BY_OTHER {
			t.Fatalf("AcquireOrRenewDvrLease(conflict): status=%v", conflict.GetStatus())
		}
		if conflict.GetLease().GetOwnerEngineId() != "engine-a" {
			t.Fatalf("AcquireOrRenewDvrLease(conflict): owner_engine_id=%q want engine-a", conflict.GetLease().GetOwnerEngineId())
		}

		current, err := leaseClient.GetDvrLease(ctx, &leasepb.GetDvrLeaseRequest{DvrId: leaseDvrID})
		if err != nil {
			t.Fatalf("GetDvrLease: %v", err)
		}
		if current.GetLease().GetOwnerEngineId() != "engine-a" {
			t.Fatalf("GetDvrLease: owner_engine_id=%q want engine-a", current.GetLease().GetOwnerEngineId())
		}

		counts, err := leaseClient.CountActiveDvrLeasesByOwner(ctx, &leasepb.CountActiveDvrLeasesByOwnerRequest{})
		if err != nil {
			t.Fatalf("CountActiveDvrLeasesByOwner: %v", err)
		}
		var found bool
		for _, item := range counts.GetCounts() {
			if item.GetOwnerEngineId() == "engine-a" && item.GetActiveDvrCount() >= 1 {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("CountActiveDvrLeasesByOwner: expected engine-a in %+v", counts.GetCounts())
		}

		fenced, err := leaseClient.ReleaseDvrLease(ctx, &leasepb.ReleaseDvrLeaseRequest{
			DvrId:        leaseDvrID,
			EngineId:     "engine-a",
			FencingToken: token + 1,
		})
		if err != nil {
			t.Fatalf("ReleaseDvrLease(fenced): %v", err)
		}
		if fenced.GetStatus() != leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_FENCED {
			t.Fatalf("ReleaseDvrLease(fenced): status=%v", fenced.GetStatus())
		}

		released, err := leaseClient.ReleaseDvrLease(ctx, &leasepb.ReleaseDvrLeaseRequest{
			DvrId:        leaseDvrID,
			EngineId:     "engine-a",
			FencingToken: token,
		})
		if err != nil {
			t.Fatalf("ReleaseDvrLease(released): %v", err)
		}
		if released.GetStatus() != leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_RELEASED {
			t.Fatalf("ReleaseDvrLease(released): status=%v", released.GetStatus())
		}

		takeover, err := leaseClient.AcquireOrRenewDvrLease(ctx, &leasepb.AcquireOrRenewDvrLeaseRequest{
			DvrId:      leaseDvrID,
			EngineId:   "engine-b",
			OwnerAddr:  "vms-engine-1:50052",
			TtlSeconds: 60,
		})
		if err != nil {
			t.Fatalf("AcquireOrRenewDvrLease(takeover): %v", err)
		}
		if takeover.GetStatus() != leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_ACQUIRED {
			t.Fatalf("AcquireOrRenewDvrLease(takeover): status=%v", takeover.GetStatus())
		}
		if takeover.GetLease().GetFencingToken() != 2 {
			t.Fatalf("AcquireOrRenewDvrLease(takeover): fencing_token=%d want 2", takeover.GetLease().GetFencingToken())
		}
	}

	raceDvrID := createSmokeDvrForLease(t, catalog, "lease-race")

	type acquireResult struct {
		status leasepb.AcquireOrRenewDvrLeaseStatus
		err    error
	}

	results := make(chan acquireResult, 2)
	var wg sync.WaitGroup
	for idx, engineID := range []string{"engine-race-a", "engine-race-b"} {
		wg.Add(1)
		go func(engineID string, idx int) {
			defer wg.Done()
			ctx, cancel := rpcCtx(10 * time.Second)
			defer cancel()

			out, err := leaseClient.AcquireOrRenewDvrLease(ctx, &leasepb.AcquireOrRenewDvrLeaseRequest{
				DvrId:      raceDvrID,
				EngineId:   engineID,
				OwnerAddr:  fmt.Sprintf("vms-engine-race-%d:50052", idx),
				TtlSeconds: 60,
			})
			if err != nil {
				results <- acquireResult{err: err}
				return
			}
			results <- acquireResult{status: out.GetStatus()}
		}(engineID, idx)
	}
	wg.Wait()
	close(results)

	var acquiredCount, conflictCount int
	for result := range results {
		if result.err != nil {
			t.Fatalf("AcquireOrRenewDvrLease(race): %v", result.err)
		}
		switch result.status {
		case leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_ACQUIRED:
			acquiredCount++
		case leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_OWNED_BY_OTHER:
			conflictCount++
		default:
			t.Fatalf("AcquireOrRenewDvrLease(race): unexpected status=%v", result.status)
		}
	}
	if acquiredCount != 1 || conflictCount != 1 {
		t.Fatalf("AcquireOrRenewDvrLease(race): acquired=%d conflict=%d want 1/1", acquiredCount, conflictCount)
	}
}

func TestSmoke_VmsDatabaseLeaseFencesPreviousGeneration(t *testing.T) {
	client, catalog := newSmokeLeaseClients(t)
	for _, test := range []struct {
		name    string
		oldBoot string
		newBoot string
		retry   leasepb.AcquireOrRenewDvrLeaseStatus
	}{
		{
			name:  "legacy",
			retry: leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_OWNED_BY_OTHER,
		},
		{
			name:    "boot_identity",
			oldBoot: "boot-a",
			newBoot: "boot-b",
			retry:   leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_RENEWED,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			dvrID := createSmokeDvrForLease(t, catalog, "lease-generation")
			ctx, cancel := rpcCtx(10 * time.Second)
			defer cancel()
			acquire := func(instance string, expected *uint64, want leasepb.AcquireOrRenewDvrLeaseStatus) *leasepb.DvrEngineLease {
				t.Helper()
				resp, err := client.AcquireOrRenewDvrLease(ctx, &leasepb.AcquireOrRenewDvrLeaseRequest{
					DvrId: dvrID, EngineId: "vms-engine-0", OwnerAddr: "vms-engine-0:50052",
					InstanceId: instance, ExpectedFencingToken: expected, TtlSeconds: 15,
				})
				if err != nil || resp.GetStatus() != want {
					t.Fatalf("acquire: status=%v error=%v, want %v", resp.GetStatus(), err, want)
				}
				return resp.GetLease()
			}
			release := func(instance string, token uint64, want leasepb.ReleaseDvrLeaseStatus) {
				t.Helper()
				resp, err := client.ReleaseDvrLease(ctx, &leasepb.ReleaseDvrLeaseRequest{
					DvrId: dvrID, EngineId: "vms-engine-0", InstanceId: instance, FencingToken: token,
				})
				if err != nil || resp.GetStatus() != want {
					t.Fatalf("release: status=%v error=%v, want %v", resp.GetStatus(), err, want)
				}
			}

			const acquired = leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_ACQUIRED
			const fenced = leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_FENCED
			const owned = leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_OWNED_BY_OTHER
			token := uint64(1)
			if item := acquire(test.oldBoot, &token, fenced); item != nil {
				t.Fatalf("renewal created a lease: %v", item)
			}
			first := acquire(test.oldBoot, nil, acquired)
			if first.GetFencingToken() != 1 || first.GetOwnerInstanceId() != test.oldBoot || first.GetRemainingTtlSeconds() != 15 {
				t.Fatalf("first lease: %v", first)
			}
			if retry := acquire(test.oldBoot, nil, test.retry); retry.GetFencingToken() != token {
				t.Fatalf("acquire retry changed generation: %v", retry)
			}
			if test.newBoot != test.oldBoot {
				acquire(test.newBoot, nil, owned)
				acquire(test.newBoot, &token, fenced)
				release(test.newBoot, token, leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_FENCED)
			}
			release(test.oldBoot, token, leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_RELEASED)
			acquire(test.oldBoot, &token, fenced)
			second := acquire(test.newBoot, nil, acquired)
			if second.GetFencingToken() != 2 || second.GetOwnerInstanceId() != test.newBoot {
				t.Fatalf("second lease: %v", second)
			}
			release(test.oldBoot, token, leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_FENCED)
			current, err := client.GetDvrLease(ctx, &leasepb.GetDvrLeaseRequest{DvrId: dvrID})
			if err != nil || current.GetLease().GetExpired() || current.GetLease().GetFencingToken() != 2 {
				t.Fatalf("current lease=%v err=%v", current.GetLease(), err)
			}
		})
	}
}

func createSmokeDvrForLease(t *testing.T, catalog catalogpb.VmsDatabaseCatalogServiceClient, prefix string) uint64 {
	t.Helper()

	ctx, cancel := rpcCtx(10 * time.Second)
	defer cancel()

	resp, err := catalog.CreateDvr(ctx, &catalogpb.CreateDvrRequest{
		Name:         prefix + "_" + fmt.Sprintf("%d", time.Now().UnixNano()),
		IpAddress:    nextIPv4(),
		Port:         37777,
		Username:     "admin",
		Password:     "smoke_pwd",
		Manufacturer: "dahua",
		Model:        "m1",
		Status:       commonpb.DvrStatus_DVR_STATUS_ACTIVE,
		MaxChannels:  16,
	})
	if err != nil {
		t.Fatalf("CreateDvr(%s): %v", prefix, err)
	}
	if resp.GetDvr().GetId() == 0 {
		t.Fatalf("CreateDvr(%s): id=0", prefix)
	}
	return resp.GetDvr().GetId()
}
