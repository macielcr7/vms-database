//go:build integration

package smoke_test

import (
	"context"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLDeviceConnectivityLoginHold(t *testing.T) {
	db := controlContentionFixture(t)
	_, dvr, camera := seedLiveScope(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	repo := mysqlalert.New(db)
	notifier := &recoveryNotifier{}
	handler := grpcsystem.NewSystemHandler(nil, repo, nil, nil, nil, nil, nil, notifier)
	at := time.Now().UTC().Truncate(time.Second).Add(-4 * time.Second)
	old := at.Add(-time.Minute)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", old, dvr)
	exec("UPDATE cameras SET status='active', updated_at=? WHERE id=?", old, camera)
	clearControlFixture(t, db, "DELETE FROM system_device_health_snapshots WHERE (resource_type='camera' AND resource_id=?) OR (resource_type='dvr' AND resource_id=?)", camera, dvr)
	engine := &commonpb.RequestContext{SourceService: "vms-engine"}
	login := &systempb.ReportDeviceConnectivityRequest{Context: engine, DvrId: dvr, ObservedAt: timestamppb.New(at)}
	channel := uint32(1)
	video := &systempb.ReportDeviceConnectivityRequest{Context: engine, DvrId: dvr, CameraId: &camera, Channel: &channel, ObservedAt: timestamppb.New(at)}
	refs := []domainsystem.DeviceHealthSnapshotRef{{ResourceType: "dvr", ResourceID: dvr}, {ResourceType: "camera", ResourceID: camera}}
	kind := "dvr"
	alert := domainsystem.AlertUpsertParams{
		ResourceType: &kind, ResourceID: &dvr, Source: "vms-engine", AlertType: "DVR_OFFLINE",
		Title: "DVR offline", Message: "test", Severity: domainsystem.AlertSeverityHigh,
	}
	opened, _, err := repo.UpsertOpen(ctx, alert)
	if err != nil {
		t.Fatal(err)
	}
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE id=?", opened.ID)
	for _, code := range []string{
		"password_invalid", "password_expired", "password_change_required", "user_locked", "locked", "blacklisted",
		"user_not_found", "username_not_found", "permission_denied", "client_not_authorized",
	} {
		message := "SDK: dvr_login_" + code + " (login rejected)"
		exec("UPDATE system_alerts SET message=?, updated_at=? WHERE id=?", message, old, opened.ID)
		for _, req := range []*systempb.ReportDeviceConnectivityRequest{login, video} {
			out, err := handler.ReportDeviceConnectivity(ctx, req)
			if err != nil || out.GetResolvedCount() != 0 || notifier.calls.Load() != 0 {
				t.Fatalf("%s: manual hold released, count=%d err=%v", code, out.GetResolvedCount(), err)
			}
		}
		s, err := repo.GetDeviceHealthSnapshots(ctx, refs)
		if err != nil || len(s) != 2 || s[0].LastSignalAt != nil || s[1].LastSignalAt == nil || !s[1].LastSignalAt.Equal(at) {
			t.Fatalf("%s: held DVR must be masked while its camera has verified video, snapshots=%+v err=%v", code, s, err)
		}
		retry := alert
		retry.Source, retry.Message = "vms-gateway", "offline"
		if a, repeated, err := repo.UpsertOpen(ctx, retry); err != nil || !repeated || a.Source != alert.Source || a.Message != message {
			t.Fatalf("%s: repeat replaced the authentication failure: %v", code, err)
		}
	}
	if _, updated, err := repo.Resolve(ctx, opened.ID, portssystem.ResolveAlertParams{ResolvedAt: time.Now()}); err != nil || !updated {
		t.Fatalf("manual resolution: updated=%t err=%v", updated, err)
	}
	if s, err := repo.GetDeviceHealthSnapshots(ctx, refs); err != nil || len(s) != 2 || s[0].LastSignalAt == nil {
		t.Fatalf("manual resolution did not release the hold: %v", err)
	}
	alert.Message = "not_dvr_login_locked dvr_login_locked_other dvr_login_timeout"
	normal, _, err := repo.UpsertOpen(ctx, alert)
	if err != nil {
		t.Fatal(err)
	}
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE id=?", normal.ID)
	exec("UPDATE system_alerts SET updated_at=? WHERE id=?", old, normal.ID)
	if out, err := handler.ReportDeviceConnectivity(ctx, login); err != nil || out.GetResolvedCount() != 1 || notifier.calls.Load() != 1 {
		t.Fatalf("unrelated SDK tokens blocked recovery: %v", err)
	}
}

func TestMySQLDeviceConnectivity(t *testing.T) {
	db := controlContentionFixture(t)
	condo, dvr, camera := seedLiveScope(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	repo := mysqlalert.New(db)
	notifier := &recoveryNotifier{}
	handler := grpcsystem.NewSystemHandler(nil, repo, nil, nil, nil, nil, nil, notifier)
	at := time.Now().UTC().Truncate(time.Second).Add(-8 * time.Second)
	old := at.Add(-time.Minute)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE dvrs SET status = 'active', updated_at = ? WHERE id = ?", old, dvr)
	exec("UPDATE cameras SET status = 'active', channel = 0, updated_at = ? WHERE id = ?", old, camera)
	clearControlFixture(t, db, "DELETE FROM system_device_health_snapshots WHERE (resource_type='camera' AND resource_id=?) OR (resource_type='dvr' AND resource_id=?)", camera, dvr)
	open := func(kind string, id uint64, name, source string) uint64 {
		t.Helper()
		alert, repeated, err := repo.UpsertOpen(ctx, domainsystem.AlertUpsertParams{
			ResourceType: &kind, ResourceID: &id, Source: source, AlertType: name,
			Title: "test", Message: "test", Severity: domainsystem.AlertSeverityHigh,
		})
		if err != nil || repeated {
			t.Fatalf("open %s repeated=%t err=%v", name, repeated, err)
		}
		clearControlFixture(t, db, "DELETE FROM system_alerts WHERE id = ?", alert.ID)
		exec("UPDATE system_alerts SET created_at=?, updated_at=? WHERE id=?", old, old, alert.ID)
		return alert.ID
	}
	deviceAlert := open("dvr", dvr, "DVR_OFFLINE", "vms-engine")
	camAlert := open("camera", camera, "CAMERA_OFFLINE", "vms-gateway")
	other := open("camera", camera, "OTHER", "vms-engine")
	refs := []domainsystem.DeviceHealthSnapshotRef{{ResourceType: "dvr", ResourceID: dvr}, {ResourceType: "camera", ResourceID: camera}}
	snapshots := func(want int) []domainsystem.DeviceHealthSnapshot {
		t.Helper()
		items, err := repo.GetDeviceHealthSnapshots(ctx, refs)
		if err != nil || len(items) != want {
			t.Fatalf("snapshots=%d want=%d err=%v", len(items), want, err)
		}
		return items
	}
	channel, otherChannel := uint32(0), uint32(1)
	engine := &commonpb.RequestContext{SourceService: "vms-engine"}
	video := &systempb.ReportDeviceConnectivityRequest{Context: engine, DvrId: dvr, CameraId: &camera, Channel: &channel, ObservedAt: timestamppb.New(at)}
	for _, req := range []*systempb.ReportDeviceConnectivityRequest{
		{DvrId: dvr, Context: &commonpb.RequestContext{SourceService: "vms-engine", CondominiumId: condo + 1}, ObservedAt: timestamppb.New(at)},
		{DvrId: dvr, Context: engine, CameraId: &camera, Channel: &otherChannel, ObservedAt: timestamppb.New(at)},
	} {
		if _, err := handler.ReportDeviceConnectivity(ctx, req); status.Code(err) != codes.NotFound {
			t.Fatalf("mismatched scope/channel: %v", err)
		}
	}
	snapshots(0)
	login := &systempb.ReportDeviceConnectivityRequest{Context: engine, DvrId: dvr, ObservedAt: timestamppb.New(at)}
	t.Run("login does not wait on unrelated alert", func(t *testing.T) {
		lock, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = lock.Rollback() }()
		if _, err := lock.ExecContext(ctx, "UPDATE system_alerts SET title='locked' WHERE id=?", other); err != nil {
			t.Fatal(err)
		}
		bounded, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		if out, err := handler.ReportDeviceConnectivity(bounded, login); err != nil || out.GetResolvedCount() != 1 {
			t.Fatalf("login: count=%d err=%v", out.GetResolvedCount(), err)
		}
	})
	if s := snapshots(1)[0]; s.ResourceType != "dvr" || s.LastSignalAt == nil || !s.LastSignalAt.Equal(at) {
		t.Fatalf("unexpected login snapshot: %+v", s)
	}
	if a, err := repo.Get(ctx, camAlert); err != nil || a.Resolved {
		t.Fatalf("login cleared camera alert: %v", err)
	}
	// A new failure during observation supersedes the prior signal.
	nextDeviceAlert := open("dvr", dvr, "DVR_OFFLINE", "vms-engine")
	t.Run("repeat committed while recovery waits", func(t *testing.T) {
		lock, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = lock.Rollback() }()
		if _, err := lock.ExecContext(ctx, "UPDATE system_alerts SET updated_at=? WHERE id=?", at, nextDeviceAlert); err != nil {
			t.Fatal(err)
		}
		bounded, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		done := make(chan controlResult[uint32], 1)
		go func() {
			out, err := handler.ReportDeviceConnectivity(bounded, login)
			done <- controlResult[uint32]{out: out.GetResolvedCount(), err: err}
		}()
		waitForControlStatements(t, bounded, db, "%candidate STRAIGHT_JOIN system_alerts%FOR UPDATE OF a%", 1)
		if err := lock.Commit(); err != nil {
			t.Fatal(err)
		}
		if result := <-done; result.err != nil || result.out != 0 {
			t.Fatalf("newer failure was lost: %+v", result)
		}
	})
	exec("UPDATE system_alerts SET updated_at=? WHERE id=?", at, camAlert)
	if out, err := handler.ReportDeviceConnectivity(ctx, video); err != nil || out.GetResolvedCount() != 0 {
		t.Fatalf("ambiguous same-second signal: count=%d err=%v", out.GetResolvedCount(), err)
	}
	for _, s := range snapshots(2) {
		if s.LastSignalAt != nil {
			t.Fatalf("same-second failure must mask signal: %+v", s)
		}
	}
	exec("UPDATE system_alerts SET updated_at=? WHERE id=?", old, nextDeviceAlert)
	if s := snapshots(2); s[0].LastSignalAt == nil || s[1].LastSignalAt != nil {
		t.Fatal("a camera outage must mask only the affected camera")
	}
	later := at.Add(2 * time.Second)
	video.ObservedAt = timestamppb.New(later)
	results := collectControlResults(t, runControlContenders(func(int) (uint32, error) {
		out, err := handler.ReportDeviceConnectivity(ctx, video)
		return out.GetResolvedCount(), err
	}))
	var total uint32
	for _, r := range results {
		total += r.out
	}
	if total != 2 || notifier.calls.Load() != 3 {
		t.Fatalf("resolutions=%d notifications=%d", total, notifier.calls.Load())
	}
	for _, id := range []uint64{deviceAlert, nextDeviceAlert, camAlert} {
		var count int
		err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM system_device_health_events h
			JOIN system_events e ON e.alert_id=h.alert_id JOIN system_alerts a ON a.id=e.alert_id
			WHERE h.alert_id=? AND a.resolved=1 AND e.state='resolved' AND h.event_type='resolved'`, id).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("alert %d resolutions=%d err=%v", id, count, err)
		}
	}
	if a, err := repo.Get(ctx, other); err != nil || a.Resolved {
		t.Fatalf("unrelated alert resolved: %v", err)
	}
	external := open("camera", camera, "CAMERA_OFFLINE", "other")
	if out, err := handler.ReportDeviceConnectivity(ctx, video); err != nil || out.GetResolvedCount() != 0 {
		t.Fatalf("external outage: count=%d err=%v", out.GetResolvedCount(), err)
	}
	if a, err := repo.Get(ctx, external); err != nil || a.Resolved {
		t.Fatalf("external alert resolved: %v", err)
	}
	items := snapshots(2)
	if err := repo.UpsertDeviceHealthSnapshotsCompact(ctx, items); err != nil {
		t.Fatal(err)
	}
	if _, err := handler.ReportDeviceConnectivity(ctx, login); err != nil {
		t.Fatal(err)
	}
	for _, s := range snapshots(2) {
		if s.LastSignalAt == nil || !s.LastSignalAt.Equal(later) {
			t.Fatalf("snapshot/replayed signal changed observation: %+v", s)
		}
	}
	parent := open("dvr", dvr, "DVR_OFFLINE", "vms-engine")
	for _, failure := range []time.Time{later, later.Add(time.Second)} {
		exec("UPDATE system_alerts SET updated_at=? WHERE id=?", failure, parent)
		for _, s := range snapshots(2) {
			if s.LastSignalAt != nil {
				t.Fatalf("parent outage must mask own and child signal: %+v", s)
			}
		}
	}
	exec("UPDATE system_alerts SET resolved=1 WHERE id=?", parent)
	if snapshots(2)[1].LastSignalAt == nil {
		t.Fatal("old unrelated failure masked newer channel evidence")
	}
	exec("UPDATE cameras SET channel=2 WHERE id=?", camera)
	if snapshots(2)[1].LastSignalAt != nil {
		t.Fatal("old signal leaked across a channel reassignment")
	}
	if _, err := handler.ReportDeviceConnectivity(ctx, video); status.Code(err) != codes.NotFound {
		t.Fatalf("accepted a report for the previous channel: %v", err)
	}
	exec("UPDATE dvrs SET status='inactive', updated_at=? WHERE id=?", old, dvr)
	if _, err := handler.ReportDeviceConnectivity(ctx, login); status.Code(err) != codes.NotFound || snapshots(2)[0].LastSignalAt != nil {
		t.Fatalf("inactive device still accepts signals: %v", err)
	}
	var eventID uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM system_events WHERE alert_id=?", other).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, _, err := repo.AcknowledgeEvent(ctx, eventID, portssystem.AcknowledgeEventParams{AcknowledgedAt: at}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := repo.ResolveEvent(ctx, eventID, portssystem.ResolveEventParams{ResolvedAt: later}); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM system_device_health_events WHERE alert_id=?", other).Scan(&count); err != nil || count != 3 {
		t.Fatalf("manual event history count=%d err=%v", count, err)
	}
}
