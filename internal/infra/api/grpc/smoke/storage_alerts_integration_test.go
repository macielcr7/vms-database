//go:build integration

package smoke_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type storageAlertNotifier struct {
	opened   atomic.Int32
	resolved atomic.Int32
}

func (n *storageAlertNotifier) NotifyAlertOpened(context.Context, domainsystem.Alert) {
	n.opened.Add(1)
}

func (n *storageAlertNotifier) NotifyAlertResolved(context.Context, domainsystem.Alert) {
	n.resolved.Add(1)
}

func TestMySQLDvrStorageAlerts(t *testing.T) {
	db := controlContentionFixture(t)
	condo, dvr, camera := seedLiveScope(t, db)
	otherCondo, otherDvr, otherCamera := seedLiveScope(t, db)
	ctx := t.Context()
	first := time.Now().UTC().Truncate(time.Second).Add(-65 * time.Second)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	binding := first.Add(-time.Second)
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", binding, dvr)
	exec("UPDATE cameras SET status='active', updated_at=? WHERE id=?", binding, camera)
	disabled := insertRPCFixture(t, db, `INSERT INTO cameras(dvr_id, channel, name, status, recording_enabled, updated_at)
VALUES (?, 2, 'disabled recording', 'active', FALSE, ?)`, dvr, binding)
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE (resource_type='dvr' AND resource_id IN (?, ?)) OR (resource_type='camera' AND resource_id IN (?, ?, ?))",
		dvr, otherDvr, camera, disabled, otherCamera)

	notifier := &storageAlertNotifier{}
	newHandler := func() *grpcsystem.SystemHandler {
		return grpcsystem.NewSystemHandler(nil, mysqlalert.New(db), nil, nil, notifier, nil, nil, notifier)
	}
	service := newHandler()
	failed := &systempb.StorageChannel{Channel: 1, Expected: true}
	recording := &systempb.StorageChannel{Channel: 1, Recording: true}
	notChecked := &systempb.StorageChannel{Channel: 1}
	disabledSample := &systempb.StorageChannel{Channel: 2, Expected: true}
	report := func(seconds int, state string, channels ...*systempb.StorageChannel) *systempb.ReportDeviceStorageRequest {
		t.Helper()
		storage := &systempb.DeviceStorage{State: state, Channels: channels}
		switch state {
		case "degraded", "unavailable":
			storage.DiskCount, storage.FailedDisks = 1, 1
		case "healthy":
			storage.DiskCount = 1
		}
		return &systempb.ReportDeviceStorageRequest{
			DvrId: dvr, Context: &commonpb.RequestContext{SourceService: "vms-engine", CondominiumId: condo},
			ObservedAt: timestamppb.New(first.Add(time.Duration(seconds) * time.Second)), Storage: storage,
		}
	}
	submit := func(req *systempb.ReportDeviceStorageRequest, resolved uint32) {
		t.Helper()
		out, err := service.ReportDeviceStorage(ctx, req)
		if err != nil || out.GetResolvedCount() != resolved {
			t.Fatalf("report %v: got %v err=%v, want %d resolutions", req, out, err, resolved)
		}
	}
	submit(report(0, "missing", failed, disabledSample), 0)
	submit(report(1, "unavailable", failed, disabledSample), 0)
	submit(report(2, "unknown", notChecked), 0)
	submit(report(3, "missing"), 0)
	if notifier.opened.Load() != 0 {
		t.Fatal("unconfirmed failure opened an alert")
	}
	req := report(6, "unknown", failed, disabledSample)
	otherService := newHandler()
	collectControlResults(t, runControlContenders(func(i int) (uint32, error) {
		h := service
		if i%2 != 0 {
			h = otherService
		}
		out, err := h.ReportDeviceStorage(ctx, req)
		return out.GetResolvedCount(), err
	}))
	if opened := notifier.opened.Load(); opened != 1 {
		t.Fatalf("inconclusive disk reading with a confirmed camera failure: notifications=%d", opened)
	}
	submit(report(7, "missing", failed, disabledSample), 0)
	if opened := notifier.opened.Load(); opened != 2 {
		t.Fatalf("opened notifications=%d, want two unique alerts", opened)
	}
	for _, item := range []struct {
		kind, alertType string
		id              uint64
	}{
		{"dvr", domainsystem.DvrStorageFailure, dvr},
		{"camera", domainsystem.CameraRecordingStopped, camera},
	} {
		var count uint64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM system_alerts WHERE resource_type=? AND resource_id=? AND alert_type=? AND resolved=0",
			item.kind, item.id, item.alertType).Scan(&count); err != nil || count != 1 {
			t.Fatalf("open alerts for %s: count=%d err=%v", item.alertType, count, err)
		}
	}
	var count uint64
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM system_alerts WHERE resource_type='camera' AND resource_id IN (?, ?) AND alert_type=?",
		disabled, otherCamera, domainsystem.CameraRecordingStopped).Scan(&count); err != nil || count != 0 {
		t.Fatalf("out-of-policy recording alerts: count=%d err=%v", count, err)
	}

	submit(report(8, "unknown", notChecked), 0)
	submit(report(14, "healthy", notChecked), 0)
	submit(report(15, "unknown", recording), 0)
	submit(report(17, "unknown", recording), 0)
	submit(report(18, "healthy", notChecked), 0)
	if resolved := notifier.resolved.Load(); resolved != 0 {
		t.Fatalf("inconclusive recovery evidence resolved %d alerts", resolved)
	}
	req = report(22, "healthy", recording)
	results := collectControlResults(t, runControlContenders(func(int) (uint32, error) {
		out, err := service.ReportDeviceStorage(ctx, req)
		return out.GetResolvedCount(), err
	}))
	var resolved uint32
	for _, result := range results {
		resolved += result.out
	}
	if resolved != 2 || notifier.resolved.Load() != 2 {
		t.Fatalf("confirmed recovery: RPC resolutions=%d notifications=%d", resolved, notifier.resolved.Load())
	}
	var alerts, events, history uint64
	if err := db.QueryRowContext(ctx, `
SELECT COUNT(DISTINCT a.id), COUNT(DISTINCT e.id), COUNT(DISTINCT h.id)
FROM system_alerts a
JOIN system_events e ON e.alert_id=a.id AND e.state='resolved'
JOIN system_device_health_events h ON h.alert_id=a.id
WHERE a.resolved=1 AND a.message LIKE '%Normalização confirmada automaticamente.'
  AND ((a.resource_type='dvr' AND a.resource_id=? AND a.alert_type=?)
    OR (a.resource_type='camera' AND a.resource_id=? AND a.alert_type=?))`,
		dvr, domainsystem.DvrStorageFailure, camera, domainsystem.CameraRecordingStopped).Scan(&alerts, &events, &history); err != nil ||
		alerts != 2 || events != 2 || history != 4 {
		t.Fatalf("final history: alerts=%d events=%d timeline=%d err=%v", alerts, events, history, err)
	}

	// A camera configuration edit invalidates pending evidence from the old binding.
	submit(report(28, "healthy", failed), 0)
	exec("UPDATE cameras SET updated_at=? WHERE id=?", first.Add(30*time.Second), camera)
	submit(report(34, "healthy", failed), 0)
	if notifier.opened.Load() != 2 {
		t.Fatal("opened a camera alert with evidence preceding a catalog edit")
	}
	submit(report(40, "healthy", failed), 0)
	if notifier.opened.Load() != 3 {
		t.Fatal("did not open camera alert on two post-edit observations")
	}
	var oldAlert uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM system_alerts WHERE resource_type='camera' AND resource_id=? AND alert_type=? AND resolved=0",
		camera, domainsystem.CameraRecordingStopped).Scan(&oldAlert); err != nil {
		t.Fatal(err)
	}

	// The same camera can open an independent incident after moving to another
	// DVR. Recovery reported by that DVR resolves its own incident.
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", binding, otherDvr)
	exec("UPDATE cameras SET dvr_id=?, channel=7, updated_at=? WHERE id=?", otherDvr, first.Add(42*time.Second), camera)
	movedReport := func(seconds int, channel *systempb.StorageChannel) *systempb.ReportDeviceStorageRequest {
		req := report(seconds, "unknown", channel)
		req.DvrId, req.Context.CondominiumId = otherDvr, otherCondo
		return req
	}
	submit(movedReport(45, &systempb.StorageChannel{Channel: 7, Expected: true}), 0)
	submit(movedReport(51, &systempb.StorageChannel{Channel: 7, Expected: true}), 0)
	if notifier.opened.Load() != 4 {
		t.Fatal("previous binding prevented a new camera incident")
	}
	submit(movedReport(52, &systempb.StorageChannel{Channel: 7, Recording: true}), 0)
	submit(movedReport(58, &systempb.StorageChannel{Channel: 7, Recording: true}), 1)
	var remaining uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM system_alerts WHERE resource_type='camera' AND resource_id=? AND alert_type=? AND resolved=0",
		camera, domainsystem.CameraRecordingStopped).Scan(&remaining); err != nil || remaining != oldAlert {
		t.Fatalf("move recovery did not preserve prior binding incident: id=%d want=%d err=%v", remaining, oldAlert, err)
	}
}
