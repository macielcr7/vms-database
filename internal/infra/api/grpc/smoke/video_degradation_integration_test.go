//go:build integration

package smoke_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type videoAlertFixture struct {
	t                *testing.T
	db               *mysqldb.DB
	dvr, camera      uint64
	channel          uint32
	start            time.Time
	repo             *mysqlalert.Repository
	services         [2]*grpcsystem.SystemHandler
	opened, resolved atomic.Uint32
	escalated        atomic.Uint32
	openID           atomic.Uint64
}

func newVideoAlertFixture(t *testing.T) *videoAlertFixture {
	t.Helper()
	db := controlContentionFixture(t)
	_, dvr, camera := seedLiveScope(t, db)
	f := &videoAlertFixture{t: t, db: db, dvr: dvr, camera: camera, channel: 1,
		start: time.Now().UTC().Truncate(time.Second).Add(-76 * time.Second), repo: mysqlalert.New(db)}
	f.exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", f.start.Add(-time.Minute), dvr)
	f.exec("UPDATE cameras SET status='active', updated_at=? WHERE id=?", f.start.Add(-time.Minute), camera)
	clearControlFixture(t, db, "DELETE FROM system_device_health_snapshots WHERE (resource_type='camera' AND resource_id=?) OR (resource_type='dvr' AND resource_id=?)", camera, dvr)
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE resource_type='camera' AND resource_id=? AND alert_type='VIDEO_DEGRADED'", camera)
	for i := range f.services {
		f.services[i] = grpcsystem.NewSystemHandler(nil, mysqlalert.New(db), nil, nil, f, f, nil, f)
	}
	return f
}

func (f *videoAlertFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.ExecContext(f.t.Context(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *videoAlertFixture) NotifyAlertOpened(ctx context.Context, a domainsystem.Alert) {
	if saved, err := f.repo.Get(ctx, a.ID); err != nil || saved.Resolved || saved.Source != "vms-engine" || saved.AlertType != "VIDEO_DEGRADED" {
		f.t.Errorf("opening notification before commit or wrong alert: %+v err=%v", saved, err)
	}
	f.opened.Add(1)
	f.openID.Store(a.ID)
}

func (f *videoAlertFixture) NotifyAlertEscalated(ctx context.Context, a domainsystem.Alert) {
	if saved, err := f.repo.Get(ctx, a.ID); err != nil || saved.ID != f.openID.Load() || saved.Resolved ||
		saved.Severity != domainsystem.AlertSeverityHigh || saved.Severity != a.Severity ||
		saved.Message != a.Message || saved.Acknowledged != a.Acknowledged {
		f.t.Errorf("escalation before commit or wrong incident: saved=%+v sent=%+v err=%v", saved, a, err)
	}
	f.escalated.Add(1)
}

func (f *videoAlertFixture) NotifyAlertResolved(ctx context.Context, a domainsystem.Alert) {
	if saved, err := f.repo.Get(ctx, a.ID); err != nil || !saved.Resolved || a.ID != f.openID.Load() {
		f.t.Errorf("resolution notification before commit or wrong alert: %+v err=%v", saved, err)
	}
	f.resolved.Add(1)
}

func (f *videoAlertFixture) send(second int, q *systempb.VideoQuality, concurrent bool) uint32 {
	f.t.Helper()
	req := &systempb.ReportDeviceConnectivityRequest{
		Context: &commonpb.RequestContext{SourceService: "vms-engine"},
		DvrId:   f.dvr, CameraId: &f.camera, Channel: &f.channel, Quality: q,
		ObservedAt: timestamppb.New(f.start.Add(time.Duration(second) * time.Second)),
	}
	call := func(i int) (uint32, error) {
		service := f.services[i%len(f.services)]
		if q == nil {
			out, err := service.ReportDeviceConnectivity(f.t.Context(), req)
			return out.GetResolvedCount(), err
		}
		out, err := service.ReportDeviceVideoQuality(f.t.Context(), req)
		return out.GetResolvedCount(), err
	}
	if !concurrent {
		count, err := call(second)
		if err != nil {
			f.t.Fatal(err)
		}
		return count
	}
	var total uint32
	for _, result := range collectControlResults(f.t, runControlContenders(call)) {
		total += result.out
	}
	return total
}

func (f *videoAlertFixture) check(open bool, openings, resolutions uint32) {
	f.t.Helper()
	if f.opened.Load() != openings || f.resolved.Load() != resolutions {
		f.t.Fatalf("notifications=%d/%d want=%d/%d", f.opened.Load(), f.resolved.Load(), openings, resolutions)
	}
	out, err := f.services[0].GetSystemDeviceHealthSnapshots(f.t.Context(), &systempb.GetSystemDeviceHealthSnapshotsRequest{
		Refs: []*systempb.SystemDeviceHealthSnapshotRef{{ResourceType: "camera", ResourceId: f.camera}, {ResourceType: "dvr", ResourceId: f.dvr}},
	})
	if err != nil || len(out.GetItems()) == 0 || out.Items[0].VideoDegradationOpen == nil || out.Items[0].GetVideoDegradationOpen() != open {
		f.t.Fatalf("snapshot expected open=%v, got %v err=%v", open, out, err)
	}
	if len(out.Items) > 1 && out.Items[1].VideoDegradationOpen != nil {
		f.t.Fatal("DVR inherited camera degradation")
	}
}

func TestMySQLDeviceVideoQualityAlertTransitions(t *testing.T) {
	f := newVideoAlertFixture(t)
	loss := &systempb.VideoQuality{State: "ok", Profile: "main", Mode: "tcp", WindowMs: 1000, Fps: 25, DroppedPackets: 1}
	ok := &systempb.VideoQuality{State: "ok", Profile: "main", Mode: "tcp", WindowMs: 1000, Fps: 25}
	f.send(1, loss, true)
	f.send(2, loss, false)
	f.check(false, 0, 0)
	f.send(3, loss, true)
	f.check(true, 1, 0)
	id := f.openID.Load()
	a, err := f.repo.Get(t.Context(), id)
	if err != nil || a.Message != "reason=dropped_packets profile=main mode=tcp" || a.Severity != domainsystem.AlertSeverityMedium {
		t.Fatalf("unexpected medium alert: %+v err=%v", a, err)
	}
	if _, _, err = f.repo.Acknowledge(t.Context(), id, portssystem.AcknowledgeAlertParams{AcknowledgedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	unrelated := insertRPCFixture(t, f.db, `INSERT INTO system_alerts (resource_type,resource_id,source,alert_type,severity,title,message)
		VALUES ('camera',?,'operator','OTHER','high','test','test')`, f.camera)
	clearControlFixture(t, f.db, "DELETE FROM system_alerts WHERE id=?", unrelated)
	f.send(4, nil, false)
	f.send(5, nil, false)
	f.check(true, 1, 0)
	bad := &systempb.VideoQuality{State: "no_video", Profile: "main", Mode: "tcp", WindowMs: 1000}
	f.send(6, bad, false)
	if f.escalated.Load() != 0 {
		t.Fatal("escalation sent before the two-window threshold")
	}
	bad.State = "frozen"
	f.send(7, bad, true)
	f.send(8, bad, false)
	f.send(9, bad, false)
	f.send(7, ok, false)
	f.check(true, 1, 0)
	a, err = f.repo.Get(t.Context(), id)
	if err != nil || !a.Acknowledged || a.Severity != domainsystem.AlertSeverityHigh || a.Message != "reason=frozen profile=main mode=tcp" {
		t.Fatalf("escalation lost identity, severity or acknowledgment: %+v err=%v", a, err)
	}
	f.send(10, ok, false)
	f.send(11, loss, false)
	f.send(12, ok, true)
	f.check(true, 1, 0)
	if resolved := f.send(13, ok, true); resolved != 1 {
		t.Fatalf("resolved=%d want 1", resolved)
	}
	f.check(false, 1, 1)
	if n := f.escalated.Load(); n != 1 {
		t.Fatalf("expected exactly one escalation for a recognized incident, got %d", n)
	}
	var count int
	err = f.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM system_device_health_events h
		JOIN system_events e ON e.alert_id=h.alert_id JOIN system_alerts a ON a.id=e.alert_id
		WHERE a.id=? AND a.acknowledged=1 AND a.resolved=1 AND e.state='resolved' AND e.message=a.message
		AND a.message='reason=frozen profile=main mode=tcp resolution=auto'`, id).Scan(&count)
	if err != nil || count != 4 {
		t.Fatalf("expected open, acknowledgement, escalation and recovery once, history=%d err=%v", count, err)
	}
	if other, err := f.repo.Get(t.Context(), unrelated); err != nil || other.Resolved {
		t.Fatal("video recovery touched another alert")
	}
}

func TestMySQLDeviceVideoQualityAlertDiscontinuity(t *testing.T) {
	f := newVideoAlertFixture(t)
	bad := &systempb.VideoQuality{State: "no_video", Profile: "main", Mode: "tcp", WindowMs: 1000}
	ok := &systempb.VideoQuality{State: "ok", Profile: "main", Mode: "tcp", WindowMs: 1000, Fps: 25}
	f.send(1, bad, false)
	f.send(2, ok, false)
	f.send(3, bad, false)
	bad.Profile = "sub"
	f.send(4, bad, false)
	bad.Mode = "mjpeg"
	f.send(5, bad, false)
	f.channel = 2
	f.exec("UPDATE cameras SET channel=?, updated_at=? WHERE id=?", f.channel, f.start, f.camera)
	f.send(6, bad, false)
	f.send(37, bad, false)
	f.check(false, 0, 0)
	f.send(38, bad, true)
	f.check(true, 1, 0)
	f.send(39, ok, false)
	f.send(70, ok, false)
	f.check(true, 1, 0)
	f.send(71, ok, false)
	f.check(false, 1, 1)
	if f.escalated.Load() != 0 {
		t.Fatal("a direct high-severity opening must not produce an escalation")
	}
}

func TestMySQLDeviceVideoQualityAlertReferencesAndManualClosure(t *testing.T) {
	f := newVideoAlertFixture(t)
	q := &systempb.VideoQuality{State: "ok", Profile: "main", Mode: "tcp", WindowMs: 1000, Fps: 20}
	for sec := 1; sec <= 3; sec++ {
		f.send(sec, q, false)
	}
	q.Profile, q.Fps = "sub", 4
	for sec := 4; sec <= 7; sec++ {
		f.send(sec, q, false)
	}
	q.Profile = "main"
	f.send(8, q, false)
	f.send(9, q, false)
	f.check(false, 0, 0)
	f.send(10, q, true)
	f.check(true, 1, 0)
	resolved, changed, err := f.repo.Resolve(t.Context(), f.openID.Load(), portssystem.ResolveAlertParams{ResolvedAt: time.Now()})
	if err != nil || !changed || resolved.Message != "reason=low_fps profile=main mode=tcp" {
		t.Fatalf("manual resolution: %+v err=%v", resolved, err)
	}
	for sec := 11; sec <= 14; sec++ {
		f.send(sec, q, false)
	}
	var learned bool
	err = f.db.QueryRowContext(t.Context(), `
SELECT main_tcp_samples = 3 AND main_tcp_fps = 4 AND active_alert_id IS NULL
FROM system_camera_video_alert_state WHERE camera_id = ?`, f.camera).Scan(&learned)
	if err != nil || !learned {
		t.Fatalf("manual resolution did not retire the reference: learned=%v err=%v", learned, err)
	}
	f.check(false, 1, 0)
	kind := "camera"
	replacement, _, err := f.repo.UpsertOpen(t.Context(), domainsystem.AlertUpsertParams{
		ResourceType: &kind, ResourceID: &f.camera, AlertType: "VIDEO_DEGRADED",
		Source: "vms-engine", Severity: domainsystem.AlertSeverityHigh, Title: "test", Message: "replacement",
	})
	if err != nil {
		t.Fatal(err)
	}
	q.Fps = 20
	f.send(15, q, false)
	f.send(16, q, false)
	f.check(true, 1, 0)
	if a, err := f.repo.Get(t.Context(), replacement.ID); err != nil || a.Resolved {
		t.Fatal("stale detector closed a replacement incident")
	}
}

func TestMySQLDeviceVideoQualityAlertConcurrentResolution(t *testing.T) {
	f := newVideoAlertFixture(t)
	q := &systempb.VideoQuality{State: "frozen", Profile: "sub", Mode: "tcp", WindowMs: 1000}
	f.send(1, q, false)
	f.send(2, q, false)
	q.State, q.Fps = "ok", 10
	f.send(3, q, false)
	f.check(true, 1, 0)
	id := f.openID.Load()
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	req := &systempb.ReportDeviceConnectivityRequest{
		Context: &commonpb.RequestContext{SourceService: "vms-engine"},
		DvrId:   f.dvr, CameraId: &f.camera, Channel: &f.channel, Quality: q,
		ObservedAt: timestamppb.New(f.start.Add(4 * time.Second)),
	}
	results := collectControlResults(t, runControlContenders(func(i int) (bool, error) {
		if i%2 == 0 {
			out, err := f.services[0].ResolveSystemAlert(ctx, &systempb.ResolveSystemAlertRequest{AlertId: id})
			return out.GetUpdated(), err
		}
		out, err := f.services[1].ReportDeviceVideoQuality(ctx, req)
		return out.GetResolvedCount() > 0, err
	}))
	var changed int
	for _, result := range results {
		if result.out {
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("manual and automatic attempts yielded %d transitions", changed)
	}
	f.check(false, 1, 1)
	var count int
	err := f.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM system_device_health_events WHERE alert_id=? AND event_type='resolved'", id).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("resolved history count=%d err=%v", count, err)
	}
}
