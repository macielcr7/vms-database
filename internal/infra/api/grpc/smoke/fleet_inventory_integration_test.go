//go:build integration

package smoke_test

import (
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type inventoryQueries struct{ calls int }

func (q *inventoryQueries) ObserveRepositoryQuery(repository, statement, kind, result string, elapsed time.Duration) {
	if repository == "system_alert" {
		q.calls++
	}
}

func TestMySQLFleetInventory(t *testing.T) {
	db := controlContentionFixture(t)
	condo, dvr, cam := seedLiveScope(t, db)
	_, _, _ = seedLiveScope(t, db)
	ctx := t.Context()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	observer := &inventoryQueries{}
	db.SetQueryObserver(observer)
	repo := mysqlalert.New(db)
	handler := grpcsystem.NewSystemHandler(nil, repo, nil, nil, nil, nil, nil, nil)
	exec("UPDATE cameras SET status='offline',name='Alpha' WHERE id=?", cam)
	other := insertRPCFixture(t, db, "INSERT INTO cameras (dvr_id,channel,name,status) VALUES (?,2,'Gamma','error')", dvr)
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE (resource_type='camera' AND resource_id IN (?,?)) OR (resource_type='dvr' AND resource_id=?)", cam, other, dvr)
	clearControlFixture(t, db, "DELETE FROM system_device_health_snapshots WHERE resource_type='camera' AND resource_id=?", cam)
	if err := repo.UpsertDeviceHealthSnapshotsCompact(ctx, []domainsystem.DeviceHealthSnapshot{
		{ResourceType: "camera", ResourceID: cam, Name: "Persisted", Status: "offline", Source: "catalog"},
	}); err != nil {
		t.Fatal(err)
	}
	alert := func(kind string, id uint64, code, level string, ack, resolved bool) uint64 {
		return insertRPCFixture(t, db, "INSERT INTO system_alerts (resource_type,resource_id,alert_type,severity,source,title,message,acknowledged,resolved) VALUES (?,?,?,?,'vms-engine','title','body',?,?)", kind, id, code, level, ack, resolved)
	}
	alert("dvr", dvr, "DVR_OFFLINE", "high", true, false)
	alert("camera", cam, "CAMERA_OFFLINE", "high", true, false)
	alert("camera", cam, "VIDEO_DEGRADED", "medium", false, false)
	top := alert("camera", cam, "UNRELATED", "low", false, false)
	alert("camera", cam, "RESOLVED", "critical", false, true)
	alert("camera", other, "CAMERA_OFFLINE", "high", true, false)
	scope := &commonpb.RequestContext{RoleId: 4, CondominiumId: condo}
	req := &systempb.ListSystemFleetInventoryRequest{Context: scope, DeviceType: "camera", Limit: 20}
	read := func(total uint64, n int) []*systempb.SystemFleetInventoryItem {
		t.Helper()
		observer.calls = 0
		page, err := handler.ListSystemFleetInventory(ctx, req)
		if err != nil || page.Total != total || len(page.Items) != n {
			t.Fatalf("filter=%v total=%d entries=%d err=%v", req, page.GetTotal(), len(page.GetItems()), err)
		}
		if observer.calls == 0 || observer.calls > 4 {
			t.Fatalf("SQL calls=%d", observer.calls)
		}
		return page.Items
	}
	first := read(2, 2)
	if first[0].Catalog.ResourceId != cam || first[0].Catalog.Name != "Alpha" || first[0].LastAlert.GetId() != top ||
		first[0].LatestSnapshot.GetName() != "Persisted" || !first[0].LatestSnapshot.GetConnectivityAlertOpen() || !first[0].LatestSnapshot.GetVideoDegradationOpen() {
		t.Fatalf("lost concurrent incident or wrong winner: %v", first[0])
	}
	if first[1].LatestSnapshot != nil || !first[1].Catalog.GetConnectivityAlertOpen() || first[1].Catalog.VideoDegradationOpen == nil || first[1].Catalog.GetVideoDegradationOpen() {
		t.Fatalf("catalog fallback incident=%v", first[1])
	}
	req.LastAlertSeverity = "high"
	req.LastAlertState = "acknowledged"
	if got := read(1, 1)[0]; got.Catalog.ResourceId != other {
		t.Fatalf("filter matched hidden alert: %v", got)
	}
	req.LastAlertSeverity = "critical"
	req.LastAlertState = "resolved"
	read(0, 0)
	req.LastAlertSeverity, req.LastAlertState = "", "open"
	read(1, 1)
	req.LastAlertState = ""
	req.AttentionOnly = true
	req.Limit = 1
	if got := read(2, 1)[0]; got.Catalog.ResourceId != other {
		t.Fatalf("error should precede offline: %v", got)
	}
	req.AfterId, req.AfterStatus, req.SkipTotal = other, "error", true
	if got := read(0, 1)[0]; got.Catalog.ResourceId != cam {
		t.Fatalf("cursor skipped offline device: %v", got)
	}
	req.AfterId, req.AfterStatus, req.SkipTotal = 0, "", false
	req.OfflineFirst = true
	if got := read(2, 1)[0]; got.Catalog.ResourceId != cam {
		t.Fatal("dashboard must show offline first")
	}
	req.OfflineFirst, req.AttentionOnly = false, false
	req.Query = "alpHa"
	read(1, 1)
	req.Query = ""
	req.Offset = 2
	read(2, 0)
	req.Offset = 0
	req.DeviceType = "dvr"
	got := read(1, 1)[0]
	if got.Catalog.ResourceId != dvr || !got.Catalog.GetConnectivityAlertOpen() || got.Catalog.VideoDegradationOpen != nil {
		t.Fatalf("DVR mismatch %v", got)
	}
	req.DeviceType = "camera"
	exec("UPDATE system_alerts SET resolved=1 WHERE resource_type='camera' AND resource_id=? AND alert_type='CAMERA_OFFLINE'", cam)
	snap := read(2, 1)[0].LatestSnapshot
	if snap.ConnectivityAlertOpen == nil || *snap.ConnectivityAlertOpen || !snap.GetVideoDegradationOpen() {
		t.Fatalf("independent resolution failed: %v", snap)
	}
	req.Context = &commonpb.RequestContext{RoleId: 4}
	if _, err := handler.ListSystemFleetInventory(ctx, req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing scope err=%v", err)
	}
}

func TestMySQLFleetInventoryBatchCost(t *testing.T) {
	if admission.Classify(systempb.VmsDatabaseSystemService_ListSystemFleetInventory_FullMethodName) != admission.Bulk {
		t.Fatal("inventory must share the bulk admission limit")
	}
	db := controlContentionFixture(t)
	condo, dvr, _ := seedLiveScope(t, db)
	exec := func(query string) {
		if _, err := db.ExecContext(t.Context(), query, dvr); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO cameras(dvr_id,channel,name) WITH RECURSIVE seq(n) AS (SELECT 2 UNION ALL SELECT n+1 FROM seq WHERE n<1000) SELECT ?,n,CONCAT('camera-',n) FROM seq")
	clearControlFixture(t, db, "DELETE a FROM system_alerts a JOIN cameras c ON a.resource_type='camera' AND a.resource_id=c.id WHERE c.dvr_id=?", dvr)
	exec("INSERT INTO system_alerts (resource_type,resource_id,alert_type,severity,source,title,message) SELECT 'camera',id,'CAMERA_OFFLINE','high','vms-engine','title','body' FROM cameras WHERE dvr_id=?")
	observer := &inventoryQueries{}
	db.SetQueryObserver(observer)
	handler := grpcsystem.NewSystemHandler(nil, mysqlalert.New(db), nil, nil, nil, nil, nil, nil)
	for _, size := range []int{20, 100, 1000} {
		req := &systempb.ListSystemFleetInventoryRequest{Context: &commonpb.RequestContext{CondominiumId: condo}, DeviceType: "camera", Limit: uint32(min(size, 100)), LastAlertSeverity: "high", LastAlertState: "open"}
		observer.calls = 0
		start := time.Now()
		rpc := 0
		for read := 0; read < size; {
			page, err := handler.ListSystemFleetInventory(t.Context(), req)
			rpc++
			if err != nil || len(page.Items) != int(req.Limit) || (!req.SkipTotal && page.Total != 1000) {
				t.Fatalf("read=%d total=%d items=%d err=%v", read, page.GetTotal(), len(page.GetItems()), err)
			}
			for _, it := range page.Items {
				if it.Catalog.GetResourceId() <= req.AfterId || it.LastAlert.GetResourceId() != it.Catalog.ResourceId {
					t.Fatal("duplicate or mismatched device")
				}
				req.AfterId = it.Catalog.ResourceId
			}
			req.SkipTotal = true
			read += len(page.Items)
		}
		if observer.calls != 1+2*rpc {
			t.Fatalf("devices=%d queries=%d RPCs=%d", size, observer.calls, rpc)
		}
		t.Logf("devices=%d RPCs=%d SQL=%d elapsed=%s", size, rpc, observer.calls, time.Since(start))
	}

	exec("UPDATE system_alerts a JOIN cameras c ON a.resource_type='camera' AND a.resource_id=c.id SET a.message=REPEAT('x',65535) WHERE c.dvr_id=? AND c.channel<=100")
	req := &systempb.ListSystemFleetInventoryRequest{Context: &commonpb.RequestContext{CondominiumId: condo}, DeviceType: "camera", Limit: 100}
	first, err := handler.ListSystemFleetInventory(t.Context(), req)
	if err != nil || !first.GetTruncated() || len(first.GetItems()) < 50 || proto.Size(first) > admission.MaxMessageBytes {
		t.Fatalf("first page bytes=%d items=%d err=%v", proto.Size(first), len(first.GetItems()), err)
	}
	req.AfterId = first.Items[len(first.Items)-1].Catalog.ResourceId
	req.Limit -= uint32(len(first.Items))
	req.SkipTotal = true
	second, err := handler.ListSystemFleetInventory(t.Context(), req)
	if err != nil || second.GetTruncated() || len(second.GetItems()) != int(req.Limit) || proto.Size(second) > admission.MaxMessageBytes || second.Items[0].Catalog.ResourceId <= req.AfterId {
		t.Fatalf("continuation bytes=%d items=%d err=%v", proto.Size(second), len(second.GetItems()), err)
	}
	t.Logf("100 maximal TEXT alerts in 2 RPCs, bytes=%d + %d", proto.Size(first), proto.Size(second))
}
