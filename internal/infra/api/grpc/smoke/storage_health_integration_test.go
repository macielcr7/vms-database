//go:build integration

package smoke_test

import (
	"context"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLDvrStorageHealth(t *testing.T) {
	db := controlContentionFixture(t)
	condo, dvr, camera := seedLiveScope(t, db)
	otherCondo, _, _ := seedLiveScope(t, db)
	ctx := t.Context()
	first := time.Now().UTC().Truncate(time.Second).Add(-12*time.Second + 123456*time.Microsecond)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", first.Add(-10*time.Second), dvr)
	exec("UPDATE cameras SET status='active', updated_at=? WHERE id=?", first.Add(-10*time.Second), camera)
	inactive := insertRPCFixture(t, db, "INSERT INTO cameras (dvr_id, channel, name, status) VALUES (?, 3, 'inactive', 'inactive')", dvr)
	exec("UPDATE cameras SET updated_at=? WHERE id=?", first.Add(-10*time.Second), inactive)
	clearControlFixture(t, db, "DELETE FROM system_device_health_snapshots WHERE resource_type='dvr' AND resource_id=?", dvr)
	repo := mysqlalert.New(db)
	handler := grpcsystem.NewSystemHandler(nil, repo, nil, nil, nil, nil, nil, nil)
	input := func(scope uint64, at time.Time, state string, disks, failed uint32) *systempb.ReportDeviceStorageRequest {
		return &systempb.ReportDeviceStorageRequest{
			Context: &commonpb.RequestContext{SourceService: "vms-engine", CondominiumId: scope},
			DvrId:   dvr, ObservedAt: timestamppb.New(at),
			Storage: &systempb.DeviceStorage{State: state, DiskCount: disks, FailedDisks: failed},
		}
	}
	submit := func(req *systempb.ReportDeviceStorageRequest, want codes.Code) {
		t.Helper()
		out, err := handler.ReportDeviceStorage(ctx, req)
		if status.Code(err) != want || out.GetResolvedCount() != 0 {
			t.Fatalf("storage report: response=%v error=%v want code %v", out, err, want)
		}
	}
	// Hold the same shared parent locks required by media foreign keys on
	// another connection. Reporting must not require upgrading either one.
	parent, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Rollback()
	var locked uint64
	if err := parent.QueryRowContext(ctx, "SELECT c.dvr_id FROM cameras c JOIN dvrs d ON d.id=c.dvr_id WHERE c.id=? FOR SHARE", camera).Scan(&locked); err != nil || locked != dvr {
		t.Fatal(locked, err)
	}
	probe := input(condo, first.Add(-time.Second), "healthy", 1, 0)
	probe.Storage.Channels = []*systempb.StorageChannel{{Channel: 1, Recording: true}}
	limited, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := handler.ReportDeviceStorage(limited, probe); err != nil {
		t.Fatal("report blocked by media foreign keys", err)
	}
	if err := parent.Rollback(); err != nil {
		t.Fatal(err)
	}

	submit(input(otherCondo, first, "healthy", 2, 0), codes.NotFound)
	submit(input(condo, first.Add(-90*time.Second), "healthy", 2, 0), codes.InvalidArgument)
	submit(input(condo, time.Now().UTC().Add(time.Second), "healthy", 2, 0), codes.InvalidArgument)

	degraded := input(condo, first, "degraded", 2, 1)
	degraded.Storage.Channels = []*systempb.StorageChannel{
		{Channel: 1, Recording: true, Expected: true}, {Channel: 3, Expected: true}, {Channel: 9, Expected: true},
	}
	collectControlResults(t, runControlContenders(func(int) (uint32, error) {
		out, err := handler.ReportDeviceStorage(ctx, degraded)
		return out.GetResolvedCount(), err
	}))
	submit(input(condo, first, "healthy", 2, 0), codes.OK)
	submit(input(condo, first.Add(-time.Microsecond), "healthy", 2, 0), codes.OK)

	var channels uint64
	var expected, recording bool
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(expected AND camera_id = ?), 0), COALESCE(MAX(recording), 0)
FROM dvr_storage_channels WHERE dvr_id = ?`, camera, dvr).Scan(&channels, &expected, &recording); err != nil ||
		channels != 1 || !expected || !recording {
		t.Fatalf("camera observations: channels=%d expected=%v recording=%v err=%v", channels, expected, recording, err)
	}

	inventory := func(scope uint64, deviceType string) []*systempb.SystemFleetInventoryItem {
		t.Helper()
		page, err := handler.ListSystemFleetInventory(ctx, &systempb.ListSystemFleetInventoryRequest{
			Context: &commonpb.RequestContext{CondominiumId: scope}, DeviceType: deviceType, Limit: 10,
		})
		if err != nil || len(page.GetItems()) == 0 {
			t.Fatalf("inventory scope=%d type=%s response=%v err=%v", scope, deviceType, page, err)
		}
		return page.Items
	}
	if entry := inventory(condo, "dvr")[0]; entry.GetCatalog().GetResourceId() != dvr || entry.GetLatestSnapshot() != nil ||
		entry.GetCatalog().GetStorage().GetState() != "degraded" || entry.GetCatalog().GetStorage().GetDiskCount() != 2 ||
		entry.GetCatalog().GetStorage().GetFailedDisks() != 1 || len(entry.GetCatalog().GetStorage().GetChannels()) != 0 ||
		!entry.GetCatalog().GetStorage().GetObservedAt().AsTime().Equal(first) {
		t.Fatalf("unexpected catalog storage snapshot: %v", entry)
	}
	for _, entry := range append(inventory(otherCondo, "dvr"), inventory(condo, "camera")...) {
		if entry.GetCatalog().GetStorage() != nil || entry.GetLatestSnapshot().GetStorage() != nil {
			t.Fatalf("storage leaked to unrelated catalog entry: %v", entry)
		}
	}
	if err := repo.UpsertDeviceHealthSnapshotsCompact(ctx, []domainsystem.DeviceHealthSnapshot{
		{ResourceType: "dvr", ResourceID: dvr, Name: "fixture", Status: "active", Source: "catalog"},
	}); err != nil {
		t.Fatal(err)
	}
	submit(input(condo, first.Add(time.Second), "unknown", 0, 0), codes.OK)
	if entry := inventory(condo, "dvr")[0]; entry.GetLatestSnapshot().GetStorage().GetState() != "unknown" {
		t.Fatalf("missing unknown observation in latest snapshot: %v", entry)
	}
	if s := inventory(condo, "dvr")[0].GetLatestSnapshot().GetStorage(); s.GetLastConclusiveState() != "degraded" || !s.GetLastConclusiveObservedAt().AsTime().Equal(first) || s.RecoveryBlocked == nil || s.GetRecoveryBlocked() {
		t.Fatal("inconclusive input changed storage decision", s)
	}
	var lastState string
	var lastAt time.Time
	if err := db.QueryRowContext(ctx, "SELECT last_conclusive_state, last_conclusive_observed_at FROM dvr_storage_health WHERE dvr_id=?", dvr).
		Scan(&lastState, &lastAt); err != nil || lastState != "degraded" || !lastAt.Equal(first) {
		t.Fatalf("last conclusive state=%q at=%v err=%v", lastState, lastAt, err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM dvr_storage_channels WHERE dvr_id=?", dvr).
		Scan(&channels); err != nil || channels != 0 {
		t.Fatalf("omitted channels were retained: count=%d err=%v", channels, err)
	}
	out, err := handler.GetSystemDeviceHealthSnapshots(ctx, &systempb.GetSystemDeviceHealthSnapshotsRequest{
		Context: &commonpb.RequestContext{CondominiumId: otherCondo},
		Refs:    []*systempb.SystemDeviceHealthSnapshotRef{{ResourceType: "dvr", ResourceId: dvr}},
	})
	if err != nil || len(out.GetItems()) != 0 {
		t.Fatalf("cross-condominium read: %v err=%v", out, err)
	}

	exec("UPDATE dvrs SET updated_at=? WHERE id=?", first.Add(2*time.Second), dvr)
	submit(input(condo, first.Add(time.Second), "healthy", 2, 0), codes.NotFound)
	submit(input(condo, first.Add(2*time.Second), "healthy", 2, 0), codes.NotFound)
	if entry := inventory(condo, "dvr")[0]; entry.GetLatestSnapshot().GetStorage() != nil {
		t.Fatalf("old storage telemetry survived a DVR edit: %v", entry)
	}
	submit(input(condo, first.Add(3*time.Second), "healthy", 2, 0), codes.OK)
	if err := db.QueryRowContext(ctx, "SELECT last_conclusive_state FROM dvr_storage_health WHERE dvr_id=?", dvr).
		Scan(&lastState); err != nil || lastState != "healthy" {
		t.Fatalf("last conclusive state=%q err=%v", lastState, err)
	}
	submit(input(condo, first.Add(4*time.Second), "unavailable", 2, 2), codes.OK)
	exec("UPDATE dvrs SET name='New name', updated_at=? WHERE id=?", first.Add(5*time.Second), dvr)
	if s := inventory(condo, "dvr")[0].GetLatestSnapshot().GetStorage(); s.GetState() != "unknown" || s.GetDiskCount() != 0 || !s.GetRecoveryBlocked() || s.GetLastConclusiveState() != "unavailable" {
		t.Fatal("renamed DVR lost storage veto or exposed stale counters", s)
	}
}
