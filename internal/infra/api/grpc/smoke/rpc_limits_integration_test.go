//go:build integration

package smoke_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBulkOperationJobPaginationMySQL(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	job := seedBulkJob(t, db, media, 75, false)
	if len(job.GetItems()) != 75 {
		t.Fatalf("legacy create returned %d items", len(job.GetItems()))
	}
	legacy, err := media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: job.GetId()})
	if err != nil || len(legacy.GetJob().GetItems()) != 75 {
		t.Fatalf("legacy get: items=%d err=%v", len(legacy.GetJob().GetItems()), err)
	}
	running := "running"
	updated, err := media.UpdateBulkOperationJob(t.Context(), &mediapb.UpdateBulkOperationJobRequest{JobId: job.GetId(), Status: &running})
	if err != nil || len(updated.GetJob().GetItems()) != 75 {
		t.Fatalf("legacy update: items=%d err=%v", len(updated.GetJob().GetItems()), err)
	}

	message := strings.Repeat("x", 65_535)
	if _, err := db.ExecContext(t.Context(), "UPDATE bulk_operation_job_items SET result_message = ? WHERE job_id = ?", message, job.GetId()); err != nil {
		t.Fatal(err)
	}
	summary, err := media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: job.GetId(), SummaryOnly: true})
	if err != nil || summary.GetJob().GetTotalItems() != 75 || len(summary.GetJob().GetItems()) != 0 {
		t.Fatalf("large summary: total=%d items=%d err=%v", summary.GetJob().GetTotalItems(), len(summary.GetJob().GetItems()), err)
	}
	page1, err := media.ListBulkOperationJobItems(t.Context(), &mediapb.ListBulkOperationJobItemsRequest{JobId: job.GetId(), Limit: 1_000_000})
	if err != nil || len(page1.GetItems()) != 50 || proto.Size(page1) >= admission.MaxMessageBytes {
		t.Fatalf("large page: items=%d size=%d err=%v", len(page1.GetItems()), proto.Size(page1), err)
	}
	cursor := page1.GetNextAfterItemId()
	if cursor != page1.GetItems()[49].GetId() || cursor == 0 {
		t.Fatalf("cursor = %d", cursor)
	}
	page2, err := media.ListBulkOperationJobItems(t.Context(), &mediapb.ListBulkOperationJobItemsRequest{JobId: job.GetId(), AfterItemId: cursor})
	if err != nil || len(page2.GetItems()) != 25 || page2.GetNextAfterItemId() != 0 {
		t.Fatalf("last page: items=%d cursor=%d err=%v", len(page2.GetItems()), page2.GetNextAfterItemId(), err)
	}
	all := append(page1.GetItems(), page2.GetItems()...)
	for i, item := range all {
		if item.GetResourceId() != uint64(i+1) || item.GetResultMessage() != message {
			t.Fatalf("incomplete result at item %d: resource=%d bytes=%d", i, item.GetResourceId(), len(item.GetResultMessage()))
		}
	}

	_, err = media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: job.GetId()})
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("oversized legacy get = %v", err)
	}
	completed := "completed"
	_, err = media.UpdateBulkOperationJob(t.Context(), &mediapb.UpdateBulkOperationJobRequest{JobId: job.GetId(), Status: &completed})
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("oversized legacy update = %v", err)
	}
	summary, err = media.GetBulkOperationJob(t.Context(), &mediapb.GetBulkOperationJobRequest{JobId: job.GetId(), SummaryOnly: true})
	if err != nil || summary.GetJob().GetStatus() != "running" {
		t.Fatalf("legacy oversized update changed job: status=%q err=%v", summary.GetJob().GetStatus(), err)
	}
	updated, err = media.UpdateBulkOperationJob(t.Context(), &mediapb.UpdateBulkOperationJobRequest{JobId: job.GetId(), Status: &completed, SummaryOnly: true})
	if err != nil || updated.GetJob().GetStatus() != "completed" || len(updated.GetJob().GetItems()) != 0 {
		t.Fatalf("summary update: status=%q items=%d err=%v", updated.GetJob().GetStatus(), len(updated.GetJob().GetItems()), err)
	}
	_, err = media.CreateBulkOperationJob(t.Context(), &mediapb.CreateBulkOperationJobRequest{RequestPayloadJson: strings.Repeat("x", admission.MaxMessageBytes+1)})
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("transport input limit = %v", err)
	}
	t.Logf("large job returned %d items in two pages, first page protobuf bytes=%d", len(all), proto.Size(page1))
}

func TestRPCAdmissionWithMySQLWorkInFlight(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	job := seedBulkJob(t, db, media, 1, true)
	if len(job.GetItems()) != 0 {
		t.Fatal("summary create returned items")
	}
	condominiumID, dvrID, cameraID := seedLiveScope(t, db)
	active := seedLiveSession(t, db, dvrID, cameraID, time.Now().Add(time.Minute))

	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var locked uint64
	if err := tx.QueryRowContext(t.Context(), "SELECT id FROM bulk_operation_jobs WHERE id = ? FOR UPDATE", job.GetId()).Scan(&locked); err != nil {
		t.Fatal(err)
	}

	const requests = 24
	results := make(chan error, requests)
	for i := range requests {
		go func(count uint32) {
			_, err := media.UpdateBulkOperationJob(t.Context(), &mediapb.UpdateBulkOperationJobRequest{
				JobId:          job.GetId(),
				ProcessedItems: &count,
				SummaryOnly:    true,
			})
			results <- err
		}(uint32(i + 1))
	}
	const bulkCapacity = 10
	for range requests - bulkCapacity {
		select {
		case err := <-results:
			if status.Code(err) != codes.ResourceExhausted {
				t.Fatalf("response under held job lock = %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("bulk queue accepted excess calls while MySQL was blocked")
		}
	}

	control, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	lease := leasepb.NewVmsDatabaseLeaseServiceClient(conn)
	if resp, err := lease.AcquireOrRenewDvrLease(control, &leasepb.AcquireOrRenewDvrLeaseRequest{DvrId: dvrID, EngineId: "limits", InstanceId: "limits-smoke", OwnerAddr: "127.0.0.1:50100", TtlSeconds: 10}); err != nil || resp.GetLease().GetDvrId() != dvrID {
		t.Fatalf("lease under load: %v", err)
	}
	if resp, err := media.RenewLiveStreamSession(control, &mediapb.RenewLiveStreamSessionRequest{SessionId: active, Context: &commonpb.RequestContext{CondominiumId: condominiumID}, TtlSeconds: 60}); err != nil || resp.GetLiveStreamSession().GetSessionId() != active {
		t.Fatalf("heartbeat under load: %v", err)
	}
	auth := authpb.NewVmsDatabaseAuthServiceClient(conn)
	if _, err := auth.GetLoginLockoutState(control, &authpb.GetLoginLockoutStateRequest{UsernameOrEmail: "limits-fixture", IpAddress: "192.0.2.60", Now: timestamppb.Now()}); err != nil {
		t.Fatalf("auth under load: %v", err)
	}
	health := grpc_health_v1.NewHealthClient(conn)
	watch, err := health.Watch(control, &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := watch.Recv(); err != nil || resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("health watch under load: status=%v err=%v", resp.GetStatus(), err)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	completed := 0
	for range bulkCapacity {
		select {
		case err := <-results:
			switch status.Code(err) {
			case codes.OK:
				completed++
			default:
				t.Fatalf("draining bulk calls: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("bulk work did not drain after releasing MySQL")
		}
	}
	if completed != bulkCapacity {
		t.Fatalf("bulk completed=%d, want %d", completed, bulkCapacity)
	}
	t.Logf("bulk completed=%d rejected=%d while lease, heartbeat, auth and health responded", completed, requests-completed)
}

func TestExpiredLiveRPCScopesRowsBeforeApplyingLimit(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	condo1, dvr1, camera1 := seedLiveScope(t, db)
	condo2, dvr2, camera2 := seedLiveScope(t, db)
	first := seedLiveSession(t, db, dvr1, camera1, time.Now().Add(-2*time.Hour))
	second := seedLiveSession(t, db, dvr2, camera2, time.Now().Add(-time.Hour))

	for _, expected := range []struct{ condoID, sessionID uint64 }{{condo1, first}, {condo2, second}} {
		page, err := media.ListExpiredLiveStreamSessions(t.Context(), &mediapb.ListExpiredLiveStreamSessionsRequest{
			Context: &commonpb.RequestContext{CondominiumId: expected.condoID}, Limit: 1,
		})
		if err != nil || len(page.GetItems()) != 1 || page.GetItems()[0].GetSessionId() != expected.sessionID {
			t.Fatalf("scoped expired list for %d = %v, %v", expected.condoID, page.GetItems(), err)
		}
	}
}

func rpcLimitsFixture(t *testing.T) (*mysqldb.DB, *grpc.ClientConn) {
	t.Helper()
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	addr := os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR")
	if dsn == "" || addr == "" {
		t.Skip("requires direct access to the migrated MySQL and Database gRPC fixtures")
	}
	db, err := mysqldb.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	conn, err := dial(addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return db, conn
}

func seedBulkJob(t *testing.T, db *mysqldb.DB, media mediapb.VmsDatabaseMediaServiceClient, count int, summaryOnly bool) *mediapb.BulkOperationJob {
	t.Helper()
	items := make([]*mediapb.CreateBulkOperationJobItem, 0, count)
	for i := range count {
		items = append(items, &mediapb.CreateBulkOperationJobItem{ResourceKind: "fixture", ResourceId: uint64(i + 1)})
	}
	resp, err := media.CreateBulkOperationJob(t.Context(), &mediapb.CreateBulkOperationJobRequest{
		OperationKind: "rpc_limits_fixture",
		ScopeKind:     "user",
		ScopeId:       1,
		Items:         items,
		SummaryOnly:   summaryOnly,
	})
	if err != nil || resp.GetJob().GetId() == 0 {
		t.Fatalf("seed job: %v", err)
	}
	job := resp.GetJob()
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM bulk_operation_job_items WHERE job_id = ?", job.GetId()); err != nil {
			t.Error(err)
		}
		if _, err := db.ExecContext(context.Background(), "DELETE FROM bulk_operation_jobs WHERE id = ?", job.GetId()); err != nil {
			t.Error(err)
		}
	})
	return job
}

func seedLiveScope(t *testing.T, db *mysqldb.DB) (uint64, uint64, uint64) {
	t.Helper()
	name := fmt.Sprintf("rpc-limits-%d", time.Now().UnixNano())
	condo := insertRPCFixture(t, db, "INSERT INTO condominiums (name) VALUES (?)", name)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM condominiums WHERE id = ?", condo); err != nil {
			t.Error(err)
		}
	})
	dvr := insertRPCFixture(t, db, "INSERT INTO dvrs (name, condominium_id, ip_address, username, manufacturer) VALUES (?, ?, ?, 'fixture', 'fixture')", name, condo, name)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM dvrs WHERE id = ?", dvr); err != nil {
			t.Error(err)
		}
	})
	camera := insertRPCFixture(t, db, "INSERT INTO cameras (dvr_id, channel, name) VALUES (?, 1, ?)", dvr, name)
	return condo, dvr, camera
}

func seedLiveSession(t *testing.T, db *mysqldb.DB, dvrID, cameraID uint64, expires time.Time) uint64 {
	t.Helper()
	return insertRPCFixture(t, db, "INSERT INTO live_stream_sessions (dvr_id, camera_id, expires_at, updated_at) VALUES (?, ?, ?, ?)", dvrID, cameraID, expires.UTC(), expires.UTC())
}

func insertRPCFixture(t *testing.T, db *mysqldb.DB, statement string, args ...any) uint64 {
	t.Helper()
	res, err := db.ExecContext(t.Context(), statement, args...)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		t.Fatalf("fixture insert id=%d err=%v", id, err)
	}
	return uint64(id)
}
