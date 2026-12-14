//go:build integration

package smoke_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	common "github.com/macielcr7/vms-database/internal/domain/repository/common"
	media "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	period "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
	workers "github.com/macielcr7/vms-database/internal/infra/repository/media/period_run/mysql"
	recording "github.com/macielcr7/vms-database/internal/infra/repository/media/recording/mysql"
	replay "github.com/macielcr7/vms-database/internal/infra/repository/media/replay_session/mysql"
	alerts "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMySQLRecordingCoverageAutoRecovery(t *testing.T) {
	db := controlContentionFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	condo, dvr, camera := seedLiveScope(t, db)
	_, otherDVR, other := seedLiveScope(t, db)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE cameras c JOIN dvrs d ON d.id=c.dvr_id SET c.status='active',c.recording_enabled=1,d.status='active' WHERE c.id IN (?,?)", camera, other)
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	add := func(dvr, camera uint64, at time.Time) uint64 {
		t.Helper()
		id := insertRPCFixture(t, db, `INSERT INTO recording_schedules(dvr_id,camera_id,schedule_name,enabled,status,start_time,end_time)
 VALUES(?,?,'automatic recovery',0,'inactive',?,?)`, dvr, camera, at.Format(time.TimeOnly), at.Add(time.Minute).Format(time.TimeOnly))
		exec(`INSERT INTO recording_schedule_runs(schedule_id,scheduled_start,scheduled_end,schedule_version,outcome,
 coverage_camera_id,coverage_channel,coverage_dvr_id,coverage_condominium_id,coverage_check_at)
 SELECT ?,?,?,REPEAT('a',64),'skipped',c.id,c.channel,d.id,d.condominium_id,? FROM cameras c JOIN dvrs d ON d.id=c.dvr_id WHERE c.id=?`,
			id, at, at.Add(time.Minute), at.Add(time.Minute), camera)
		return id
	}
	again := func(id uint64) {
		exec("UPDATE recording_schedule_runs SET coverage_check_at=scheduled_end WHERE schedule_id=?", id)
	}
	count := func(camera uint64, periods, replays int) {
		t.Helper()
		var p, r int
		err := db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM period_recordings WHERE camera_id=?),
 (SELECT COUNT(*) FROM replay_sessions WHERE camera_id=?)`, camera, camera).Scan(&p, &r)
		if err != nil || p != periods || r != replays {
			t.Fatalf("camera %d periods=%d replays=%d: %v", camera, p, r, err)
		}
	}
	h := grpcsystem.NewSystemHandler(nil, alerts.New(db), nil, nil, nil, nil, nil, nil)
	req := &pb.ReconcileRecordingCoverageRequest{Context: &commonpb.RequestContext{SourceService: "vms-scheduler"}, GraceSeconds: 120, Limit: 10}
	check := func(want uint32) {
		t.Helper()
		res, err := h.ReconcileRecordingCoverage(ctx, req)
		if err != nil || res.RecoveryRequested != want {
			t.Fatalf("want %d requested, got %v err=%v", want, res, err)
		}
	}
	incomplete := add(dvr, camera, start.Add(-10*time.Minute))
	exec("UPDATE recording_schedule_runs SET coverage_channel=NULL WHERE schedule_id=?", incomplete)
	first := add(dvr, camera, start)
	check(0)
	count(camera, 0, 0)
	var cleared bool
	if err := db.QueryRowContext(ctx, "SELECT coverage_check_at IS NULL FROM recording_schedule_runs WHERE schedule_id=?", incomplete).Scan(&cleared); err != nil || !cleared {
		t.Fatal("incomplete occurrence was not consumed", err)
	}
	req.AutoRecoveryLimit = 17
	req.AutoRecoveryMaxSeconds = 60
	if _, err := h.ReconcileRecordingCoverage(ctx, req); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	req.AutoRecoveryLimit = 1
	req.AutoRecoveryCameraIds = []uint64{other}
	again(first)
	check(0)
	req.AutoRecoveryCameraIds = nil
	req.AutoRecoveryMaxSeconds = 30
	again(first)
	check(0)
	count(camera, 0, 0)
	req.AutoRecoveryMaxSeconds = 60
	// Even a canceled legacy request may later be reactivated.
	legacyStart := start.Add(-5 * time.Minute)
	add(dvr, camera, legacyStart)
	legacyID := insertRPCFixture(t, db, `INSERT INTO period_recordings(dvr_id,camera_id,start_time,end_time,release_at,status)
 VALUES(?,?,?,?,?,'canceled')`, dvr, camera, legacyStart.Add(time.Second), legacyStart.Add(10*time.Second), start)
	check(0)
	count(camera, 1, 0)
	exec("DELETE FROM period_recordings WHERE id=?", legacyID)
	again(first)
	check(1)
	count(camera, 1, 0)

	var id uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM period_recordings WHERE auto_schedule_id=? AND user_id IS NULL AND assisted_recovery=1", first).Scan(&id); err != nil {
		t.Fatal(err)
	}
	// The normal and assisted endpoints share the exact identity. Partial
	// overlaps must also be denied on the direct replay and recording paths.
	manual := media.PeriodRecordingCreateParams{DvrID: dvr, CameraID: camera, CondominiumID: condo, StartTime: start, EndTime: start.Add(time.Minute), ReleaseAt: start.Add(2 * time.Minute)}
	for _, assisted := range []bool{true, false} {
		manual.Assisted = assisted
		got, err := period.New(db).Create(ctx, manual)
		if err != nil || got.ID != id {
			t.Fatalf("manual id %d %v", got.ID, err)
		}
	}
	manual.StartTime = start.Add(5 * time.Second)
	if _, err := period.New(db).Create(ctx, manual); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("period overlap %v", err)
	}
	if _, err := replay.New(db).Create(ctx, media.ReplaySessionCreateParams{DvrID: dvr, CameraID: camera, StartTime: manual.StartTime, EndTime: manual.EndTime}); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("replay overlap %v", err)
	}
	if _, err := recording.New(db).Create(ctx, media.RecordingCreateParams{DvrID: dvr, CameraID: camera, StartTime: manual.StartTime, EndTime: manual.EndTime}); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("recording overlap %v", err)
	}
	second := add(dvr, camera, start.Add(2*time.Minute))
	third := add(otherDVR, other, start.Add(time.Minute))
	again(first)
	check(0)
	count(other, 0, 0)
	req.AutoRecoveryLimit = 2
	again(second)
	again(third)
	check(1)
	count(camera, 1, 0)
	count(other, 1, 0)
	// A changed channel between admission and claim blocks the replay.
	exec("UPDATE cameras SET channel=channel+1 WHERE id=?", other)
	var otherID uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM period_recordings WHERE auto_schedule_id=?", third).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	w := workers.New(db)
	if claim, err := w.ClaimPeriodRun(ctx, otherID, "wrong-channel", 60); err != nil || claim.Acquired || claim.PeriodStatus != "failed" {
		t.Fatal(claim, err)
	}
	count(other, 1, 0)
	var wg sync.WaitGroup
	var winner atomic.Uint64
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item, err := w.ClaimPeriodRun(ctx, id, "worker", 60)
			if err != nil {
				t.Error(err)
				return
			}
			if item.Acquired && (item.AutoRecoveryChannel == nil || *item.AutoRecoveryChannel != 1) {
				t.Error("missing original channel")
			}
			if item.Acquired && !winner.CompareAndSwap(0, item.ReplaySessionID) {
				t.Error("double claim")
			}
		}()
	}
	wg.Wait()
	rid := winner.Load()
	if rid == 0 {
		t.Fatal("no claim")
	}
	count(camera, 1, 1)
	// A positive refusal before SDK admission keeps the ID and delays
	// redelivery even when the consumer and database scanner both run.
	for _, reason := range []string{"engine_attempt_uncertain: dispatching", "engine_rejected_before_start: replay_capacity_reached"} {
		if ok, err := w.FinishPeriodRun(ctx, id, "worker", rid, false, true, reason); err != nil || !ok {
			t.Fatal(reason, ok, err)
		}
	}
	if got, err := w.ClaimPeriodRun(ctx, id, "early", 60); err != nil || got.Acquired {
		t.Fatal(got, err)
	}
	exec("UPDATE period_recordings SET release_at=UTC_TIMESTAMP()-INTERVAL 1 SECOND WHERE id=?", id)
	if got, err := w.ClaimPeriodRun(ctx, id, "worker", 60); err != nil || !got.Acquired || !got.ReplayProvenUnstarted || got.ReplaySessionID != rid {
		t.Fatal(got, err)
	}
	count(camera, 1, 1)
	for _, mark := range []bool{true, false} {
		if ok, err := w.FinishPeriodRun(ctx, id, "worker", rid, false, mark, "replay_started"); err != nil || !ok {
			t.Fatalf("mark %t %v", mark, err)
		}
		if mark {
			if _, reserved, err := replay.New(db).ReserveRecovery(ctx, rid, 0); err != nil || reserved {
				t.Fatalf("manual recovery raced with dispatch: reserved=%v err=%v", reserved, err)
			}
		}
	}
	again(second)
	check(0)
	exec("UPDATE replay_sessions SET status='completed',conversion_status='converting' WHERE id=?", rid)
	again(second)
	check(0)
	exec("UPDATE replay_sessions SET conversion_status='completed',mp4_file_path='replay.mp4',mp4_file_size=200,mp4_duration_seconds=60 WHERE id=?", rid)
	again(first)
	again(second)
	check(1)
	count(camera, 2, 1)
	var state string
	if err := db.QueryRowContext(ctx, "SELECT state FROM recording_coverage_history WHERE schedule_id=? ORDER BY id DESC LIMIT 1", first).Scan(&state); err != nil || state != "recovered" {
		t.Fatal(state, err)
	}
	if got, err := w.ClaimPeriodRun(ctx, id, "redelivery", 60); err != nil || got.Acquired {
		t.Fatal(got, err)
	}
	count(camera, 2, 1)
	// Exhausting the capacity budget releases the slot but never replaces
	// the replay, even after a fresh coverage sweep on the same occurrence.
	var nextID, nextReplay uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM period_recordings WHERE auto_schedule_id=?", second).Scan(&nextID); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		if i != 0 {
			exec("UPDATE period_recordings SET release_at=UTC_TIMESTAMP()-INTERVAL 1 SECOND WHERE id=?", nextID)
		}
		got, err := w.ClaimPeriodRun(ctx, nextID, "capacity", 60)
		if err != nil || !got.Acquired || !got.ReplayProvenUnstarted {
			t.Fatal(got, err)
		}
		if i == 0 {
			nextReplay = got.ReplaySessionID
		}
		if nextReplay != got.ReplaySessionID {
			t.Fatal("retry replaced replay")
		}
		for _, reason := range []string{"engine_attempt_uncertain: dispatching", "engine_rejected_before_start: replay_capacity_reached"} {
			if ok, err := w.FinishPeriodRun(ctx, nextID, "capacity", nextReplay, false, true, reason); err != nil || !ok {
				t.Fatal(reason, ok, err)
			}
		}
	}
	if got, err := w.ClaimPeriodRun(ctx, nextID, "redelivery", 60); err != nil || got.Acquired || got.PeriodStatus != "failed" {
		t.Fatal(got, err)
	}
	again(second)
	check(0)
	count(camera, 2, 2)
	var attempts uint32
	if err := db.QueryRowContext(ctx, "SELECT auto_dispatches FROM period_recordings WHERE id=?", nextID).Scan(&attempts); err != nil || attempts != 4 {
		t.Fatal("attempts after capacity refusals", attempts, err)
	}

	// Manual closure during preparation must block dispatch and preserve the
	// linked replay for inspection instead of starting another download.
	last := add(dvr, camera, start.Add(6*time.Minute))
	check(1)
	var lastID uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM period_recordings WHERE auto_schedule_id=?", last).Scan(&lastID); err != nil {
		t.Fatal(err)
	}
	item, err := w.ClaimPeriodRun(ctx, lastID, "prepared", 60)
	if err != nil || !item.Acquired {
		t.Fatal(item, err)
	}
	exec("UPDATE system_alerts SET resolved=1 WHERE id=(SELECT coverage_alert_id FROM recording_schedule_runs WHERE schedule_id=?)", last)
	if ok, err := w.FinishPeriodRun(ctx, lastID, "prepared", item.ReplaySessionID, false, true, "engine_attempt_uncertain: dispatching"); err != nil || ok {
		t.Fatal(ok, err)
	}
	if got, err := w.ClaimPeriodRun(ctx, lastID, "late", 60); err != nil || got.Acquired || got.PeriodStatus != "failed" {
		t.Fatal(got, err)
	}
	count(camera, 3, 3)
}

func TestMySQLRecordingCoverageConcurrentAdmission(t *testing.T) {
	db := controlContentionFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	var cams []uint64
	for range 6 {
		condo, dvr, cam := seedLiveScope(t, db)
		cams = append(cams, cam)
		if _, err := db.ExecContext(ctx, "UPDATE cameras c JOIN dvrs d ON d.id=c.dvr_id SET c.status='active', c.recording_enabled=1,d.status='active' WHERE c.id=?", cam); err != nil {
			t.Fatal(err)
		}
		id := insertRPCFixture(t, db, `INSERT INTO recording_schedules(dvr_id,camera_id,schedule_name,enabled,status,start_time,end_time)
 VALUES(?,?,'concurrent recovery',0,'inactive','01:00:00','01:01:00')`, dvr, cam)
		if _, err := db.ExecContext(ctx, `INSERT INTO recording_schedule_runs(schedule_id,scheduled_start,scheduled_end,schedule_version,outcome,
 coverage_camera_id,coverage_channel,coverage_dvr_id,coverage_condominium_id,coverage_check_at)
 VALUES(?,?,?,REPEAT('a',64),'skipped',?,1,?,?,?)`, id, start, start.Add(time.Minute), cam, dvr, condo, start.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	h := grpcsystem.NewSystemHandler(nil, alerts.New(db), nil, nil, nil, nil, nil, nil)
	req := &pb.ReconcileRecordingCoverageRequest{Context: &commonpb.RequestContext{SourceService: "vms-scheduler"}, GraceSeconds: 120, Limit: 1, AutoRecoveryLimit: 1, AutoRecoveryMaxSeconds: 60, AutoRecoveryCameraIds: cams}
	var wg sync.WaitGroup
	var total atomic.Uint32
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := h.ReconcileRecordingCoverage(ctx, req)
			if err != nil {
				t.Error(err)
				return
			}
			total.Add(res.RecoveryRequested)
		}()
	}
	wg.Wait()
	if total.Load() != 1 {
		t.Fatalf("admitted %d with limit 1", total.Load())
	}
	var periods int
	for _, cam := range cams {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM period_recordings WHERE camera_id=?", cam).Scan(&n); err != nil {
			t.Fatal(err)
		}
		periods += n
	}
	if periods != 1 {
		t.Fatal(periods)
	}
}
