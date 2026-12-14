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
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLDeviceVideoQuality(t *testing.T) {
	db := controlContentionFixture(t)
	_, dvr, camera := seedLiveScope(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	repo := mysqlalert.New(db)
	notifier := &recoveryNotifier{}
	handler := grpcsystem.NewSystemHandler(nil, repo, nil, nil, nil, nil, nil, notifier)
	first := time.Now().UTC().Truncate(time.Second).Add(-12*time.Second + 123*time.Millisecond)
	if first.Minute() == 59 && first.Second() > 49 {
		first = first.Add(-20 * time.Second)
	}
	old := first.Add(-2 * time.Minute)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", old, dvr)
	exec("UPDATE cameras SET status='active', updated_at=? WHERE id=?", old, camera)
	clearControlFixture(t, db, "DELETE FROM system_device_health_snapshots WHERE (resource_type='camera' AND resource_id=?) OR (resource_type='dvr' AND resource_id=?)", camera, dvr)
	clearControlFixture(t, db, "DELETE FROM system_alerts WHERE resource_type='camera' AND resource_id=? AND alert_type='VIDEO_DEGRADED'", camera)
	if err := repo.UpsertDeviceHealthSnapshotsCompact(ctx, []domainsystem.DeviceHealthSnapshot{
		{ResourceType: "dvr", ResourceID: dvr, Name: "fixture", Status: "active", Source: "catalog"},
	}); err != nil {
		t.Fatal(err)
	}
	checkDVR := func(want *time.Time) {
		t.Helper()
		devices, err := repo.GetDeviceHealthSnapshots(ctx, []domainsystem.DeviceHealthSnapshotRef{{ResourceType: "dvr", ResourceID: dvr}})
		if err != nil || len(devices) != 1 || devices[0].Quality != nil {
			t.Fatalf("DVR inherited channel telemetry: %+v err=%v", devices, err)
		}
		got := devices[0].LastSignalAt
		if (want == nil) != (got == nil) || (want != nil && !got.Equal(want.Truncate(time.Second))) {
			t.Fatalf("DVR signal=%v want=%v", got, want)
		}
	}
	for kind, id := range map[string]uint64{"camera": camera, "dvr": dvr} {
		alert := insertRPCFixture(t, db, `INSERT INTO system_alerts
			(resource_type,resource_id,source,alert_type,severity,title,message,created_at,updated_at)
			VALUES (?,?,'vms-engine',CONCAT(UPPER(?),'_OFFLINE'),'high','test','test',?,?)`, kind, id, kind, old, old)
		clearControlFixture(t, db, "DELETE FROM system_alerts WHERE id=?", alert)
	}
	expired := first.Truncate(time.Hour).Add(-720 * time.Hour)
	exec(`INSERT INTO system_camera_video_quality_hours
		(camera_id,hour_slot,dvr_id,channel,hour_start,first_sample_at,observed_at,
		valid_count,no_video_count,frozen_count,total_dropped_packets,
		video_state,profile,mode,fps,bitrate_kbps,dropped_packets,window_ms)
		VALUES (?,?,?,1,?,?,?,500,0,0,1000,'ok','main','tcp',15,100,20,1000)`,
		camera, expired.Unix()/3600%720, dvr, expired, expired, expired)
	history := func(start, end *timestamppb.Timestamp) *systempb.DeviceAvailability {
		t.Helper()
		out, err := handler.ListSystemDeviceHealthEvents(ctx, &systempb.ListSystemDeviceHealthEventsRequest{
			ResourceType: "camera", ResourceId: camera, StartAt: start, EndAt: end,
			Limit: 1, Offset: 99, IncludeAvailability: true,
		})
		if err != nil || out.GetAvailability() == nil {
			t.Fatalf("history err=%v", err)
		}
		return out.GetAvailability()
	}
	if item := history(timestamppb.New(expired.Add(-time.Hour)), nil); item.SampleCount != 0 || item.SampledAvailabilityPercent != nil || !item.QualityPartial {
		t.Fatalf("expired window included: %v", item)
	}
	snapshot := func() *systempb.SystemDeviceHealthSnapshot {
		t.Helper()
		out, err := handler.GetSystemDeviceHealthSnapshots(ctx, &systempb.GetSystemDeviceHealthSnapshotsRequest{
			Refs: []*systempb.SystemDeviceHealthSnapshotRef{{ResourceType: "camera", ResourceId: camera}},
		})
		if err != nil || len(out.GetItems()) != 1 {
			t.Fatalf("snapshot err=%v items=%d", err, len(out.GetItems()))
		}
		return out.Items[0]
	}
	channel := uint32(1)
	report := func(at time.Time, state, profile string, fps float64, drops uint64) *systempb.ReportDeviceConnectivityRequest {
		return &systempb.ReportDeviceConnectivityRequest{
			Context: &commonpb.RequestContext{SourceService: "vms-engine"},
			DvrId:   dvr, CameraId: &camera, Channel: &channel, ObservedAt: timestamppb.New(at),
			Quality: &systempb.VideoQuality{State: state, Profile: profile, Mode: "tcp", Fps: fps,
				BitrateKbps: 150, DroppedPackets: drops, WindowMs: 1000},
		}
	}
	submit := func(req *systempb.ReportDeviceConnectivityRequest, want uint32) {
		t.Helper()
		out, err := handler.ReportDeviceVideoQuality(ctx, req)
		if err != nil || out.GetResolvedCount() != want {
			t.Fatalf("report %s resolved=%d want=%d err=%v", req.GetQuality().GetState(), out.GetResolvedCount(), want, err)
		}
	}
	empty := report(first, "no_video", "sub", 0, 3)
	collectControlResults(t, runControlContenders(func(int) (uint32, error) {
		out, err := handler.ReportDeviceVideoQuality(ctx, empty)
		return out.GetResolvedCount(), err
	}))
	submit(report(first.Add(-time.Millisecond), "ok", "main", 20, 80), 0)
	legacy := report(first.Add(-time.Second), "ok", "main", 10, 0)
	legacy.Quality = nil
	if out, err := handler.ReportDeviceConnectivity(ctx, legacy); err != nil || out.GetResolvedCount() != 0 {
		t.Fatalf("stale legacy signal resolved an alert: %v", err)
	}
	if item := snapshot(); item.GetLastSignalAt() != nil || item.GetQuality().GetState() != "no_video" ||
		!item.GetQuality().GetObservedAt().AsTime().Equal(first) || item.GetQuality().GetProfile() != "sub" {
		t.Fatalf("negative quality overwritten by stale video: %v", item)
	}
	if a := history(nil, nil); a.SampleCount != 1 || a.NoVideoCount != 1 || a.SampledAvailabilityPercent == nil || a.GetSampledAvailabilityPercent() != 0 || a.DroppedPackets != 3 {
		t.Fatalf("duplicate, stale or expired sample counted: %v", a)
	}
	submit(report(first.Add(time.Second), "frozen", "sub", 10, 5), 0)
	checkDVR(nil)
	if notifier.calls.Load() != 0 {
		t.Fatal("a negative window resolved a connectivity alert")
	}
	validAt := first.Add(2 * time.Second)
	submit(report(validAt, "ok", "sub", 12.5, 7), 2)
	submit(report(validAt, "ok", "sub", 12.5, 7), 0)
	if notifier.calls.Load() != 2 {
		t.Fatalf("notifications=%d", notifier.calls.Load())
	}
	if item := snapshot(); item.GetLastSignalAt() == nil || item.GetQuality().GetFps() != 12.5 || item.GetQuality().GetDroppedPackets() != 7 {
		t.Fatalf("valid signal missing: %v", item)
	}
	submit(report(first.Add(3*time.Second), "no_video", "main", 0, 9), 0)
	checkDVR(&validAt)
	if item := snapshot(); item.GetLastSignalAt() != nil || item.GetQuality().GetState() != "no_video" {
		t.Fatalf("negative window displayed a prior positive signal: %v", item)
	}
	last := first.Add(4 * time.Second)
	submit(report(last, "ok", "main", 25, 11), 0)
	a := history(timestamppb.New(first), timestamppb.New(last))
	if a.SampleCount != 5 || a.ValidSampleCount != 2 || a.NoVideoCount != 2 || a.FrozenCount != 1 ||
		a.DroppedPackets != 35 || a.GetSampledAvailabilityPercent() != 40 || a.QualityPartial {
		t.Fatalf("wrong quality totals: %v", a)
	}
	if partial := history(timestamppb.New(validAt), nil); !partial.QualityPartial || partial.SampledAvailabilityPercent != nil {
		t.Fatalf("cut bucket presented as exact: %v", partial)
	}
	items, err := repo.GetDeviceHealthSnapshots(ctx, []domainsystem.DeviceHealthSnapshotRef{{ResourceType: "camera", ResourceID: camera}})
	if err != nil || len(items) != 1 {
		t.Fatalf("snapshot read: %v", err)
	}
	if err := repo.UpsertDeviceHealthSnapshotsCompact(ctx, items); err != nil || snapshot().GetQuality().GetProfile() != "main" {
		t.Fatalf("scheduler overwrote measurement: %v", err)
	}
	exec("UPDATE cameras SET channel=2 WHERE id=?", camera)
	if snapshot().GetQuality() != nil || history(nil, nil).SampleCount != 0 {
		t.Fatal("quality leaked to another channel")
	}
}
