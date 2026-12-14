//go:build integration

package smoke_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	grpcmedia "github.com/macielcr7/vms-database/internal/infra/api/grpc/media"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	workers "github.com/macielcr7/vms-database/internal/infra/repository/media/period_run/mysql"
	schedules "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_schedule/mysql"
	alerts "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	media "github.com/macielcr7/vms-proto-go/gen/database/media"
	system "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestMySQLRecordingCoveragePolicies(t *testing.T) {
	db := controlContentionFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	condo, dvr, cam := seedLiveScope(t, db)
	other, _, _ := seedLiveScope(t, db)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "UPDATE dvrs SET condominium_id=? WHERE id=?", condo, dvr); err != nil {
			t.Error(err)
		}
		if _, err := db.ExecContext(context.Background(), "DELETE FROM recording_recovery_policies WHERE condominium_id=?", condo); err != nil {
			t.Error(err)
		}
	})
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE cameras c JOIN dvrs d ON d.id=c.dvr_id SET c.status='active',c.recording_enabled=1,d.status='active' WHERE c.id=?", cam)
	api := grpcmedia.NewMediaHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, schedules.New(db), nil, nil, nil)
	monitor := grpcsystem.NewSystemHandler(nil, alerts.New(db), nil, nil, nil, nil, nil, nil)
	admin := &commonpb.RequestContext{SourceService: "vms-gateway", UserId: 1, RoleId: 1}
	tenant := &commonpb.RequestContext{SourceService: "vms-gateway", UserId: 2, CondominiumId: other}
	read := func(rc *commonpb.RequestContext, scope string, id uint64) *media.RecordingRecoveryResponse {
		t.Helper()
		result, err := api.GetRecordingRecovery(ctx, &media.GetRecordingRecoveryRequest{Context: rc, Scope: scope, TargetId: id})
		if err != nil || result.GetReport() == nil {
			t.Fatal(result, err)
		}
		return result.Report
	}
	write := func(scope string, id uint64, mode string, secs uint32) *media.RecordingRecoveryResponse {
		t.Helper()
		prev := read(admin, scope, id)
		result, err := api.SetRecordingRecovery(ctx, &media.SetRecordingRecoveryRequest{Context: admin, Scope: scope, TargetId: id,
			CondominiumId: prev.CondominiumId, DvrId: prev.DvrId, Revision: prev.Revision, Mode: mode, MaxSeconds: secs})
		if err != nil || result.GetReport().GetRevision() != prev.Revision+1 {
			t.Fatal(prev, result, err)
		}
		return result.Report
	}
	// The new monitor publishes the cap even on an idle tick. Missing and
	// expired heartbeats must not present the last observed capacity as live.
	exec("DELETE FROM recording_recovery_runtime")
	if r := read(admin, "camera", cam); r.RuntimeKnown || r.Available != 0 {
		t.Fatal(r)
	}
	req := &system.ReconcileRecordingCoverageRequest{Context: &commonpb.RequestContext{SourceService: "vms-scheduler"}, Limit: 10, GraceSeconds: 120, AutoRecoveryLimit: 2, AutoRecoveryMaxSeconds: 90, AutoRecoveryCameraIds: []uint64{cam}}
	check := func(want uint32) {
		t.Helper()
		res, err := monitor.ReconcileRecordingCoverage(ctx, req)
		if err != nil || res.RecoveryRequested != want {
			t.Fatal(want, res, err)
		}
	}
	check(0)
	if r := read(admin, "camera", cam); !r.RuntimeKnown || !r.Restricted || !r.Allowed || r.Available != 2 || r.EffectiveMaxSeconds != 90 {
		t.Fatal(r)
	}
	if _, err := api.GetRecordingRecovery(ctx, &media.GetRecordingRecoveryRequest{Context: tenant, Scope: "camera", TargetId: cam}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	if _, err := api.SetRecordingRecovery(ctx, &media.SetRecordingRecoveryRequest{Context: tenant, Scope: "camera", TargetId: cam, CondominiumId: condo, DvrId: dvr, Mode: "disabled"}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	// Concurrent editors at revision zero have one winner.
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := api.SetRecordingRecovery(ctx, &media.SetRecordingRecoveryRequest{Context: admin, Scope: "condominium", TargetId: condo, CondominiumId: condo, Mode: "disabled"})
			if err == nil {
				wins.Add(1)
			} else if status.Code(err) != codes.Aborted {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("CAS winners", wins.Load())
	}
	if r := read(admin, "camera", cam); r.EffectiveSource != "condominium" || r.EffectiveMode != "disabled" {
		t.Fatal(r)
	}
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	sid := insertRPCFixture(t, db, `INSERT INTO recording_schedules(dvr_id,camera_id,schedule_name,enabled,status,start_time,end_time)
 VALUES(?,?,'policy test',0,'inactive','01:00:00','01:01:00')`, dvr, cam)
	exec(`INSERT INTO recording_schedule_runs(schedule_id,scheduled_start,scheduled_end,schedule_version,outcome,
 coverage_camera_id,coverage_channel,coverage_dvr_id,coverage_condominium_id,coverage_check_at)
 VALUES(?,?,?,REPEAT('a',64),'skipped',?,1,?,?,?)`, sid, start, start.Add(time.Minute), cam, dvr, condo, start.Add(time.Minute))
	again := func(want uint32) {
		t.Helper()
		exec("UPDATE recording_schedule_runs SET coverage_check_at=scheduled_end WHERE schedule_id=?", sid)
		check(want)
	}
	check(0)
	write("dvr", dvr, "enabled", 40)
	if r := read(admin, "camera", cam); r.EffectiveSource != "dvr" || r.EffectiveMaxSeconds != 40 {
		t.Fatal(r)
	}
	again(0)
	if r := write("camera", cam, "enabled", 300); r.EffectiveSource != "camera" || r.EffectiveMaxSeconds != 90 {
		t.Fatal(r)
	}
	req.AutoRecoveryCameraIds = []uint64{cam + 1}
	again(0)
	if r := read(admin, "camera", cam); r.Allowed || !r.Restricted {
		t.Fatal(r)
	}
	req.AutoRecoveryCameraIds = []uint64{cam}
	again(1)
	again(0)
	if r := read(admin, "dvr", dvr); r.Queued != 1 || r.Available != 1 || r.Attempts_24H != 0 {
		t.Fatal(r)
	}
	if r := read(tenant, "global", 0); r.Queued != 0 || r.SchedulerLimit != 0 || r.CapacityVisible || r.Available != 0 || r.CondominiumId != other {
		t.Fatal(r)
	}
	if r := write("camera", cam, "inherit", 0); r.EffectiveSource != "dvr" || r.Queued != 1 {
		t.Fatal(r)
	}
	var id uint64
	if err := db.QueryRowContext(ctx, "SELECT id FROM period_recordings WHERE auto_schedule_id=?", sid).Scan(&id); err != nil {
		t.Fatal(err)
	}
	w := workers.New(db)
	claim, err := w.ClaimPeriodRun(ctx, id, "worker", 60)
	if err != nil || !claim.Acquired {
		t.Fatal(claim, err)
	}
	rid := claim.ReplaySessionID
	for _, reason := range []string{"engine_attempt_uncertain: dispatching", "engine_attempt_uncertain: engine_response_unknown"} {
		if ok, err := w.FinishPeriodRun(ctx, id, "worker", rid, false, true, reason); err != nil || !ok {
			t.Fatal(reason, err)
		}
	}
	if r := read(admin, "condominium", condo); r.Queued != 0 || r.Running != 1 || r.Attempts_24H != 1 || r.Available != 1 {
		t.Fatal(r)
	}
	if ok, err := w.FinishPeriodRun(ctx, id, "worker", rid, false, false, "replay_started"); err != nil || !ok {
		t.Fatal(err)
	}
	exec("UPDATE replay_sessions SET status='completed',conversion_status='converting' WHERE id=?", rid)
	if r := read(admin, "camera", cam); r.Running != 1 || r.Recovered_24H != 0 || r.Available != 1 {
		t.Fatal(r)
	}
	exec("UPDATE replay_sessions SET conversion_status='completed',mp4_file_path='recovered.mp4',mp4_file_size=1234,mp4_duration_seconds=60 WHERE id=?", rid)
	exec("UPDATE period_recordings SET created_at=UTC_TIMESTAMP()-INTERVAL 25 SECOND WHERE id=?", id)
	again(0)
	if r := read(admin, "camera", cam); r.Running != 0 || r.Available != 2 || r.Recovered_24H != 1 || r.AvgSeconds_24H < 25 || r.Attempts_24H != 1 || r.Failed_24H != 0 {
		t.Fatal(r)
	}
	if r := read(tenant, "global", 0); r.Attempts_24H != 0 || r.Recovered_24H != 0 || r.AvgSeconds_24H != 0 {
		t.Fatal(r)
	}
	exec("UPDATE period_recordings SET created_at=UTC_TIMESTAMP()-INTERVAL 25 HOUR WHERE id=?", id)
	if r := read(admin, "camera", cam); r.Attempts_24H != 0 || r.Recovered_24H != 0 || r.AvgSeconds_24H != 0 {
		t.Fatal(r)
	}
	exec("UPDATE period_recordings SET created_at=UTC_TIMESTAMP()-INTERVAL 25 SECOND WHERE id=?", id)
	exec("UPDATE recording_recovery_runtime SET observed_at=UTC_TIMESTAMP()-INTERVAL 181 SECOND")
	if r := read(admin, "camera", cam); r.RuntimeKnown || r.Available != 0 || r.SchedulerLimit != 0 {
		t.Fatal(r)
	}
	exec("UPDATE dvrs SET condominium_id=? WHERE id=?", other, dvr)
	if r := read(tenant, "camera", cam); r.Revision != 0 || r.EffectiveSource != "scheduler" || r.Recovered_24H != 0 || r.Attempts_24H != 0 {
		t.Fatal(r)
	}
	_, err = api.SetRecordingRecovery(ctx, &media.SetRecordingRecoveryRequest{Context: admin, Scope: "camera", TargetId: cam, CondominiumId: condo, DvrId: dvr, Mode: "disabled", Revision: 2})
	if status.Code(err) != codes.Aborted {
		t.Fatal(err)
	}
}
