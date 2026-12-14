//go:build integration

package smoke_test

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	media "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcmedia "github.com/macielcr7/vms-database/internal/infra/api/grpc/media"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	schedulemysql "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_schedule/mysql"
	runs "github.com/macielcr7/vms-database/internal/infra/repository/media/schedule_run/mysql"
	alerts "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type coverageNotifications struct{ opened, resolved atomic.Int32 }

func (n *coverageNotifications) NotifyAlertOpened(context.Context, domain.Alert)   { n.opened.Add(1) }
func (n *coverageNotifications) NotifyAlertResolved(context.Context, domain.Alert) { n.resolved.Add(1) }

func TestMySQLRecordingCoverage(t *testing.T) {
	db := controlContentionFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	condo, dvr, camera := seedLiveScope(t, db)
	worker := runs.New(db)
	notifications := new(coverageNotifications)
	h := grpcsystem.NewSystemHandler(nil, alerts.New(db), nil, nil, notifications, nil, nil, notifications)
	req := &pb.ReconcileRecordingCoverageRequest{Context: &commonpb.RequestContext{SourceService: "vms-scheduler"}, GraceSeconds: 120, Limit: 10}
	req.Context.CondominiumId = condo
	if _, err := h.ReconcileRecordingCoverage(ctx, req); status.Code(err) != codes.PermissionDenied {
		t.Fatal("scoped request", err)
	}
	req.Context.CondominiumId = 0
	req.Limit = 101
	if _, err := h.ReconcileRecordingCoverage(ctx, req); status.Code(err) != codes.InvalidArgument {
		t.Fatal("limit", err)
	}
	req.Limit = 10
	var now time.Time
	if err := db.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	schedule := func(start time.Time) uint64 {
		t.Helper()
		end := start.Add(time.Minute)
		id := insertRPCFixture(t, db, `INSERT INTO recording_schedules(dvr_id,camera_id,schedule_name,enabled,status,start_time,end_time,next_run_time)
 VALUES(?,?,'coverage',1,'active',?,?,?)`, dvr, camera, start.Format(time.TimeOnly), end.Format(time.TimeOnly), start)
		ref := media.ScheduleRunRef{ScheduleID: id, ScheduledStart: start, AttemptToken: "coverage-test"}
		claim, err := worker.Claim(ctx, ref)
		if err != nil || claim.Status != media.ScheduleRunAcquired || !claim.ScheduledEnd.Equal(end) {
			t.Fatalf("claim %+v %v", claim, err)
		}
		if err = worker.Finish(ctx, media.FinishScheduleRun{Ref: ref, Outcome: media.ScheduleRunSkipped, Reason: "occurrence_missed", NextRun: start.AddDate(0, 0, 1)}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	check := func(checked, opened, resolved, deferred uint32) {
		t.Helper()
		got, err := h.ReconcileRecordingCoverage(ctx, req)
		if err != nil || got.Checked != checked || got.Opened != opened || got.Resolved != resolved || got.Deferred != deferred {
			t.Fatalf("check %v %v", got, err)
		}
	}
	again := func(id uint64) {
		exec("UPDATE recording_schedule_runs SET coverage_check_at=scheduled_end WHERE schedule_id=?", id)
	}
	first := now.Add(-45 * time.Minute)
	id := schedule(first)
	report := grpcmedia.NewMediaHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, schedulemysql.New(db), nil, nil, nil)
	filter := &mediapb.ListRecordingCoverageRequest{Context: &commonpb.RequestContext{CondominiumId: condo}, From: timestamppb.New(first), To: timestamppb.New(first.Add(time.Hour)), DvrId: dvr, CameraId: camera}
	history := func(states string) []*mediapb.RecordingCoverageObservation {
		t.Helper()
		res, err := report.ListRecordingCoverage(ctx, filter)
		if err != nil || res.Truncated {
			t.Fatal(res, err)
		}
		var found []string
		for _, o := range res.Items {
			found = append(found, o.State)
		}
		if strings.Join(found, ",") != states {
			t.Fatalf("got %v, want %s", found, states)
		}
		return res.Items
	}
	history("pending")
	filter.CondominiumId = condo + 1
	if _, err := report.ListRecordingCoverage(ctx, filter); status.Code(err) != codes.PermissionDenied {
		t.Fatal(err)
	}
	filter.CondominiumId = 0
	filter.Context.CondominiumId = condo + 1
	history("")
	filter.Context.CondominiumId = condo
	filter.To = timestamppb.New(first.Add(32 * 24 * time.Hour))
	if _, err := report.ListRecordingCoverage(ctx, filter); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	filter.To = timestamppb.New(first.Add(time.Minute))
	// An edit must not change the period of a prior occurrence.
	exec("UPDATE recording_schedules SET end_time='23:59:59', enabled=0 WHERE id=?", id)
	schedule(now.Add(-90 * time.Second))
	exec(`INSERT INTO recording_schedule_runs(schedule_id,scheduled_start,schedule_version,outcome) VALUES(?,?,REPEAT('a',64),'skipped')`, id, first.Add(-time.Hour))
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := h.ReconcileRecordingCoverage(ctx, req); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if notifications.opened.Load() != 1 {
		t.Fatalf("opened %d", notifications.opened.Load())
	}
	check(0, 0, 0, 0)
	var alertID uint64
	var message string
	readAlert := func(scheduleID uint64) uint64 {
		t.Helper()
		var found uint64
		if err := db.QueryRowContext(ctx, `SELECT a.id,e.message FROM recording_schedule_runs s
    JOIN system_alerts a ON a.id=s.coverage_alert_id JOIN system_events e ON e.alert_id=a.id
    WHERE s.schedule_id=? AND a.resource_id=? AND a.resolved=0`, scheduleID, camera).Scan(&found, &message); err != nil {
			t.Fatal(err)
		}
		return found
	}
	alertID = readAlert(id)
	if !strings.HasPrefix(message, "Lacuna de "+first.Format(time.RFC3339)+" a "+first.Add(time.Minute).Format(time.RFC3339)+".") {
		t.Fatal(message)
	}
	exec("UPDATE system_alerts SET acknowledged=1 WHERE id=?", alertID)
	addRecording := func(start time.Time, dur float64, state string) uint64 {
		return insertRPCFixture(t, db, `INSERT INTO recordings(dvr_id,camera_id,file_name,file_path,start_time,end_time,status,conversion_status,mp4_file_path,mp4_file_size,mp4_duration_seconds)
  VALUES(?,?,'item.dav','item.dav',?,?,'completed',?,'item.mp4',456,?)`, dvr, camera, start, start.Add(30*time.Second), state, dur)
	}
	again(id)
	check(1, 0, 0, 0)
	gapObservations := history("gap")
	if len(gapObservations) != 1 || gapObservations[0].GetRecoveryReason() != "scheduler_disabled" ||
		gapObservations[0].GetRecoveryCheckedAt() == nil || gapObservations[0].GetRecoveryNextAt() == nil ||
		gapObservations[0].GetRecoveryNextAt().AsTime().Before(gapObservations[0].GetRecoveryCheckedAt().AsTime()) {
		t.Fatal("latest gap recovery metadata", gapObservations)
	}
	addRecording(first, 30, "completed")
	again(id)
	check(1, 0, 0, 0)
	if readAlert(id) != alertID || !strings.HasPrefix(message, "Lacuna de "+first.Add(30*time.Second).Format(time.RFC3339)) {
		t.Fatal("partial recovery", message)
	}
	exec(`INSERT INTO replay_sessions(dvr_id,camera_id,start_time,end_time,status,conversion_status,mp4_file_path,mp4_file_size,mp4_duration_seconds)
 VALUES(?,?,?,?,'completed','completed','replay.mp4',123,30)`, dvr, camera, first.Add(30*time.Second), first.Add(time.Minute))
	repair := insertRPCFixture(t, db, `INSERT INTO system_alerts(alert_type,severity,title,message,source,resource_type,resource_id)
 SELECT 'MEDIA_MISSING','high','repair','repair','vms-convert','replay',id FROM replay_sessions WHERE camera_id=?`, camera)
	again(id)
	check(1, 0, 0, 0)
	if readAlert(id) != alertID || !strings.Contains(message, "reparo") {
		t.Fatal("unreadable media resolved gap", message)
	}
	exec("UPDATE system_alerts SET resolved=1 WHERE id=?", repair)
	again(id)
	check(1, 0, 1, 0)
	if notifications.resolved.Load() != 1 || notifications.opened.Load() != 1 {
		t.Fatal("repeat notification")
	}
	var resolved, ack bool
	if err := db.QueryRowContext(ctx, "SELECT resolved,acknowledged FROM system_alerts WHERE id=?", alertID).Scan(&resolved, &ack); err != nil || !resolved || !ack {
		t.Fatal("state", err)
	}
	observations := history("recovered,review,gap,gap")
	if len(observations[2].Gaps) != 1 || !observations[2].Gaps[0].Start.AsTime().Equal(first.Add(30*time.Second)) || len(observations[0].Gaps) != 0 {
		t.Fatal(observations)
	}
	next := now.Add(-6 * time.Minute)
	id = schedule(next)
	file := addRecording(next, 30, "converting")
	addRecording(next.Add(30*time.Second), 30, "completed")
	check(1, 0, 0, 1)
	exec("UPDATE recordings SET conversion_status='completed',mp4_duration_seconds=9.04 WHERE id=?", file)
	again(id)
	check(1, 1, 0, 0)
	alertID = readAlert(id)
	if !strings.Contains(message, "diverge") {
		t.Fatal("ambiguous duration presented as a gap", message)
	}
	exec("UPDATE system_alerts SET resolved=1 WHERE id=?", alertID)
	again(id)
	check(1, 0, 0, 0)
	check(0, 0, 0, 0)
	filter.From = timestamppb.New(next)
	filter.To = timestamppb.New(next.Add(time.Minute))
	history("review")
	// A large response must never expose partial data as a complete report.
	exec(`INSERT INTO recording_coverage_history(schedule_id,scheduled_start,state,gaps)
        WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<50)
        SELECT ?,?,'review',JSON_ARRAY() FROM n a CROSS JOIN n b LIMIT 1500`, id, next)
	if got, err := report.ListRecordingCoverage(ctx, filter); err != nil || !got.Truncated || len(got.Items) != 0 || got.NextPageToken != "" {
		t.Fatal("truncation", err)
	}
	filter.PageSize = 500
	for index, size := range []int{500, 500, 500, 1} {
		page, err := report.ListRecordingCoverage(ctx, filter)
		if err != nil || page.GetTruncated() || len(page.GetItems()) != size ||
			(page.GetNextPageToken() != "") != (index < 3) {
			t.Fatalf("page %d: items=%d truncated=%v token=%v err=%v", index, len(page.GetItems()), page.GetTruncated(), page.GetNextPageToken() != "", err)
		}
		filter.PageToken = page.NextPageToken
	}
	filter.PageSize = 0

	schedule(now.Add(-2 * time.Hour))
	exec("UPDATE cameras SET channel=channel+1 WHERE id=?", camera)
	check(1, 0, 0, 0)
	check(0, 0, 0, 0)
	history("")
	// Report-only job: the only replay and recordings are the fixtures above.
	var records, replays, orders int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM recordings WHERE camera_id=?),
 (SELECT COUNT(*) FROM replay_sessions WHERE camera_id=?),(SELECT COUNT(*) FROM period_recordings WHERE camera_id=?)`, camera, camera, camera).Scan(&records, &replays, &orders); err != nil || records != 3 || replays != 1 || orders != 0 {
		t.Fatal(records, replays, orders, err)
	}
}

func TestMySQLRecordingCoveragePagination(t *testing.T) {
	db := controlContentionFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	condo, dvr, camera := seedLiveScope(t, db)
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	insertRun := func(at time.Time) uint64 {
		t.Helper()
		id := insertRPCFixture(t, db, `INSERT INTO recording_schedules(dvr_id,camera_id,schedule_name,enabled,status,start_time,end_time,next_run_time)
 VALUES(?,?,'coverage page',1,'active','12:00:00','12:01:00',?)`, dvr, camera, at)
		if _, err := db.ExecContext(ctx, `INSERT INTO recording_schedule_runs(schedule_id,scheduled_start,scheduled_end,schedule_version,outcome,
 coverage_camera_id,coverage_dvr_id,coverage_condominium_id,coverage_channel,coverage_check_at,recovery_reason,recovery_checked_at,recovery_next_at)
 SELECT ?,?,?,REPEAT('a',64),'skipped',c.id,c.dvr_id,?,c.channel,?,'scheduler_disabled',?,? FROM cameras c WHERE c.id=?`,
			id, at, at.Add(time.Minute), condo, at, start, start.Add(time.Hour), camera); err != nil {
			t.Fatal(err)
		}
		return id
	}
	insertRun(start.Add(-time.Minute))
	insertRun(start)
	withHistory := insertRun(start)
	insertRun(start)
	if _, err := db.ExecContext(ctx, `INSERT INTO recording_coverage_history(schedule_id,scheduled_start,observed_at,state,gaps) VALUES
 (?,?,?,'gap',JSON_ARRAY()), (?,?,?,'review',JSON_ARRAY())`, withHistory, start, start.Add(10*time.Minute), withHistory, start, start); err != nil {
		t.Fatal(err)
	}
	h := grpcmedia.NewMediaHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, schedulemysql.New(db), nil, nil, nil)
	filter := &mediapb.ListRecordingCoverageRequest{
		Context: &commonpb.RequestContext{CondominiumId: condo}, DvrId: dvr, CameraId: camera,
		From: timestamppb.New(start.Add(-time.Minute)), To: timestamppb.New(start.Add(time.Minute)),
	}
	legacy, err := h.ListRecordingCoverage(ctx, filter)
	if err != nil || legacy.GetTruncated() || len(legacy.GetItems()) != 5 || legacy.GetNextPageToken() != "" ||
		legacy.Items[1].GetState() != "review" || legacy.Items[1].GetRecoveryReason() != "scheduler_disabled" ||
		legacy.Items[2].GetState() != "gap" || legacy.Items[2].GetRecoveryReason() != "" {
		t.Fatalf("legacy order/recovery reason: %v %v", legacy, err)
	}
	filter.PageSize = 1
	for index, expected := range legacy.Items {
		page, err := h.ListRecordingCoverage(ctx, filter)
		if err != nil || page.GetTruncated() || len(page.GetItems()) != 1 || !proto.Equal(page.Items[0], expected) ||
			(page.GetNextPageToken() != "") != (index < len(legacy.Items)-1) {
			t.Fatalf("page %d: %v %v", index, page, err)
		}
		filter.PageToken = page.NextPageToken
		if index == 0 {
			filter.Context.CondominiumId++
			if _, err := h.ListRecordingCoverage(ctx, filter); status.Code(err) != codes.InvalidArgument {
				t.Fatalf("another tenant's token: %v", err)
			}
			filter.Context.CondominiumId--
		}
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err := h.ListRecordingCoverage(canceled, filter); status.Code(err) != codes.Canceled {
		t.Fatalf("canceled coverage query: %v", err)
	}

	if _, err := db.ExecContext(ctx, `UPDATE recording_coverage_history SET gaps=JSON_ARRAY(JSON_OBJECT('fixture',REPEAT('x',524288)))
 WHERE schedule_id=? AND state='gap'`, withHistory); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		page, err := h.ListRecordingCoverage(ctx, filter)
		if err != nil || page.GetTruncated() || len(page.GetItems()) != 1 || page.GetNextPageToken() == "" {
			t.Fatalf("lookahead should not use the previous page's byte budget: %v %v", page, err)
		}
		filter.PageToken = page.NextPageToken
	}
	page, err := h.ListRecordingCoverage(ctx, filter)
	if err != nil || !page.GetTruncated() || len(page.GetItems()) != 0 || page.GetNextPageToken() != "" {
		t.Fatalf("oversized page: %v %v", page, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE recording_coverage_history SET gaps=JSON_ARRAY(JSON_OBJECT('fixture',REPEAT('x',310000)))
 WHERE schedule_id=?`, withHistory); err != nil {
		t.Fatal(err)
	}
	filter.PageSize = 0
	filter.PageToken = ""
	if page, err := h.ListRecordingCoverage(ctx, filter); err != nil || !page.GetTruncated() || len(page.GetItems()) != 0 || page.GetNextPageToken() != "" {
		t.Fatalf("oversized legacy response: %v %v", page, err)
	}
	filter.PageSize = 3
	page, err = h.ListRecordingCoverage(ctx, filter)
	if err != nil || page.GetTruncated() || len(page.GetItems()) != 2 || page.Items[1].GetState() != "review" || page.GetNextPageToken() == "" {
		t.Fatalf("page should stop before crossing the gap byte budget: %v %v", page, err)
	}
	filter.PageToken = page.NextPageToken
	page, err = h.ListRecordingCoverage(ctx, filter)
	if err != nil || page.GetTruncated() || len(page.GetItems()) != 3 || page.Items[0].GetState() != "gap" ||
		page.Items[0].GetRecoveryReason() != "" || page.GetNextPageToken() != "" {
		t.Fatalf("observation beyond the gap byte budget was skipped: %v %v", page, err)
	}
}
