//go:build integration

package smoke_test

import (
	"database/sql"
	"testing"
	"time"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	workers "github.com/macielcr7/vms-database/internal/infra/repository/media/period_run/mysql"
	schedules "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_schedule/mysql"
	replay "github.com/macielcr7/vms-database/internal/infra/repository/media/replay_session/mysql"
	alerts "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The storage interlock acts at admission, claim and the last durable fence.
// No hardware or Engine is needed. All media identities live in a disposable DB.
func TestMySQLStorageRecoveryInterlock(t *testing.T) {
	db := controlContentionFixture(t)
	ctx := t.Context()
	condo, dvr, camera := seedLiveScope(t, db)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	instant := time.Now().UTC().Truncate(time.Second).Add(-85 * time.Second)
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", instant, dvr)
	exec("UPDATE cameras SET status='active',recording_enabled=1,updated_at=? WHERE id=?", instant, camera)
	h := grpcsystem.NewSystemHandler(nil, alerts.New(db), nil, nil, nil, nil, nil, nil)
	observe := func(state string, disks, failed uint32) {
		t.Helper()
		instant = instant.Add(4 * time.Second)
		_, err := h.ReportDeviceStorage(ctx, &pb.ReportDeviceStorageRequest{
			Context: &commonpb.RequestContext{SourceService: "vms-engine", CondominiumId: condo},
			DvrId:   dvr, ObservedAt: timestamppb.New(instant),
			Storage: &pb.DeviceStorage{State: state, DiskCount: disks, FailedDisks: failed},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	start := instant.Add(-time.Hour)
	add := func() uint64 {
		t.Helper()
		start = start.Add(3 * time.Minute)
		schedule := insertRPCFixture(t, db, `INSERT INTO recording_schedules
(dvr_id,camera_id,schedule_name,enabled,status,start_time,end_time) VALUES(?,?,'storage',0,'inactive',?,?)`,
			dvr, camera, start.Format(time.TimeOnly), start.Add(time.Minute).Format(time.TimeOnly))
		exec(`INSERT INTO recording_schedule_runs(schedule_id,scheduled_start,scheduled_end,schedule_version,outcome,
coverage_camera_id,coverage_channel,coverage_dvr_id,coverage_condominium_id,coverage_check_at)
SELECT ?,?,?,REPEAT('a',64),'skipped',id,channel,dvr_id,?,? FROM cameras WHERE id=?`,
			schedule, start, start.Add(time.Minute), condo, start.Add(time.Minute), camera)
		return schedule
	}
	evaluate := func(schedule uint64, wanted uint32, rows uint64) uint64 {
		t.Helper()
		exec("UPDATE recording_schedule_runs SET coverage_check_at=scheduled_end WHERE schedule_id=?", schedule)
		out, err := h.ReconcileRecordingCoverage(ctx, &pb.ReconcileRecordingCoverageRequest{
			Context: &commonpb.RequestContext{SourceService: "vms-scheduler"}, Limit: 10, GraceSeconds: 120,
			AutoRecoveryLimit: 1, AutoRecoveryMaxSeconds: 60, AutoRecoveryCameraIds: []uint64{camera},
		})
		if err != nil || out.GetRecoveryRequested() != wanted || (wanted == 0 && out.GetRecoveryDeferred() == 0) {
			t.Fatalf("want %d requests, got %v err=%v", wanted, out, err)
		}
		var count, id uint64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*),COALESCE(MAX(id),0) FROM period_recordings WHERE auto_schedule_id=?", schedule).Scan(&count, &id); err != nil || count != rows {
			t.Fatal("unexpected reservations", count, id, err)
		}
		return id
	}
	reconcile := func(schedule uint64, wanted uint32) uint64 {
		t.Helper()
		return evaluate(schedule, wanted, uint64(wanted))
	}
	checkReport := func(current, last string, blocked bool) {
		t.Helper()
		got, err := schedules.New(db).GetRecovery(ctx, ports.RecoveryTarget{Scope: "camera", TargetID: camera, RequestCondominiumID: condo})
		if err != nil || got.StorageState != current || got.LastConclusiveState != last || got.RecoveryBlocked != blocked || got.LastConclusiveObservedAt.IsZero() || got.StorageObservedAt.Before(got.LastConclusiveObservedAt) {
			t.Fatalf("storage report: %+v err=%v", got, err)
		}
	}
	worker := workers.New(db)
	first := add()
	observe("unavailable", 1, 1)
	reconcile(first, 0)
	observe("unknown", 0, 0)
	reconcile(first, 0)
	observe("missing", 0, 0)
	reconcile(first, 0)
	// A remaining usable disk permits admission at the next coverage check.
	observe("degraded", 2, 1)
	id := reconcile(first, 1)
	firstID := id
	observe("unavailable", 1, 1)
	if run, err := worker.ClaimPeriodRun(ctx, id, "before-link", 60); err != nil || run.Acquired || run.PeriodStatus != "failed" || run.ReplaySessionID != 0 {
		t.Fatal("storage failed after reservation", run, err)
	}
	// A disk failure detected after linking must fence dispatch and release
	// the slot. A repeated delivery cannot create a replacement replay.
	observe("healthy", 1, 0)
	second := add()
	id = reconcile(second, 1)
	secondID := id
	run, err := worker.ClaimPeriodRun(ctx, id, "before-send", 60)
	if err != nil || !run.Acquired || !run.ReplayProvenUnstarted {
		t.Fatal(run, err)
	}
	observe("missing", 0, 0)
	if ok, err := worker.FinishPeriodRun(ctx, id, "before-send", run.ReplaySessionID, false, true, "engine_attempt_uncertain: dispatching"); ok || err != nil {
		t.Fatal("dispatch allowed after disk loss", ok, err)
	}
	if repeated, err := worker.ClaimPeriodRun(ctx, id, "redelivery", 60); err != nil || repeated.Acquired || repeated.PeriodStatus != "failed" {
		t.Fatal("redelivery", repeated, err)
	}
	var blocked, replays, dispatches int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(replay_session_id),SUM(auto_dispatches)
FROM period_recordings WHERE camera_id=? AND status='failed' AND status_message='automatic_recovery_storage_unavailable'`, camera).Scan(&blocked, &replays, &dispatches); err != nil || blocked != 2 || replays != 1 || dispatches != 0 {
		t.Fatal("blocked periods, replays and dispatches", blocked, replays, dispatches, err)
	}
	for _, periodID := range []uint64{firstID, secondID} {
		var reason string
		var checkedAt, nextAt sql.NullTime
		if err := db.QueryRowContext(ctx, `SELECT s.recovery_reason,s.recovery_checked_at,s.recovery_next_at
FROM recording_schedule_runs s JOIN period_recordings p
 ON p.auto_schedule_id=s.schedule_id AND p.auto_scheduled_start=s.scheduled_start
WHERE p.id=?`, periodID).Scan(&reason, &checkedAt, &nextAt); err != nil ||
			reason != "storage_unavailable" || !checkedAt.Valid || !nextAt.Valid || nextAt.Time.Before(checkedAt.Time) {
			t.Fatal("storage recovery reason and check time", reason, checkedAt, nextAt, err)
		}
	}
	secondReplay := run.ReplaySessionID
	// A capacity refusal is a positive no-start proof. On redelivery all
	// workers must keep the same ID and observe the newly failed disk.
	observe("healthy", 1, 0)
	retry := add()
	id = reconcile(retry, 1)
	run, err = worker.ClaimPeriodRun(ctx, id, "capacity", 60)
	if err != nil || !run.Acquired {
		t.Fatal(run, err)
	}
	for _, message := range []string{"engine_attempt_uncertain: dispatching", "engine_rejected_before_start: replay_capacity_reached"} {
		if ok, err := worker.FinishPeriodRun(ctx, id, "capacity", run.ReplaySessionID, false, true, message); err != nil || !ok {
			t.Fatal(message, ok, err)
		}
	}
	observe("unavailable", 1, 1)
	exec("UPDATE period_recordings SET release_at=UTC_TIMESTAMP()-INTERVAL 1 SECOND WHERE id=?", id)
	if got, err := worker.ClaimPeriodRun(ctx, id, "capacity-retry", 60); err != nil || got.Acquired || got.PeriodStatus != "failed" || got.ReplaySessionID != run.ReplaySessionID {
		t.Fatal("retry changed the replay", got, err)
	}
	var reason string
	if err := db.QueryRowContext(ctx, `SELECT conversion_error FROM replay_sessions WHERE id=? AND status='failed'
 AND conversion_status='skipped' AND period_run_unstarted_for_id=?`, run.ReplaySessionID, id).Scan(&reason); err != nil || reason != "automatic_recovery_storage_unavailable" {
		t.Fatal("expected safe refusal", reason, err)
	}
	// An operator's independent request remains available while the
	// interlock is active, including assisted requests with no auto origin.
	manual := insertRPCFixture(t, db, `INSERT INTO period_recordings(dvr_id,camera_id,start_time,end_time,release_at,status,assisted_recovery)
VALUES(?,?,?,?,?,'pending',1)`, dvr, camera, start.Add(-40*time.Minute), start.Add(-39*time.Minute), start)
	if got, err := worker.ClaimPeriodRun(ctx, manual, "operator", 60); err != nil || !got.Acquired || got.AutoRecoveryChannel != nil {
		t.Fatal("manual request gated by automatic policy", got, err)
	}

	// Editing metadata and an inconclusive reading are not proof of repair.
	exec("UPDATE dvrs SET name='renamed',updated_at=? WHERE id=?", instant.Add(time.Second), dvr)
	third := add()
	checkReport("unknown", "unavailable", true)
	reconcile(third, 0)
	observe("unknown", 0, 0)
	checkReport("unknown", "unavailable", true)
	reconcile(third, 0)
	observe("healthy", 1, 0)
	checkReport("healthy", "healthy", false)

	// All three windows must resume in place. While the single slot is
	// occupied, another suspended period must remain deferred.
	resume := func(schedule, period, replay uint64, owner string) uint64 {
		t.Helper()
		if got := reconcile(schedule, 1); got != period {
			t.Fatalf("replaced period %d with %d", period, got)
		}
		got, err := worker.ClaimPeriodRun(ctx, period, owner, 60)
		if err != nil || !got.Acquired || !got.ReplayProvenUnstarted || got.ReplaySessionID == 0 ||
			(replay != 0 && got.ReplaySessionID != replay) {
			t.Fatal("lost identity on repair", got, err)
		}
		return got.ReplaySessionID
	}
	linked := resume(first, firstID, 0, "before-link-repaired")
	evaluate(second, 0, 1)
	deny := func(period, replay uint64, owner string) {
		t.Helper()
		observe("missing", 0, 0)
		if ok, err := worker.FinishPeriodRun(ctx, period, owner, replay, false, true, "engine_attempt_uncertain: dispatching"); ok || err != nil {
			t.Fatal("dispatch allowed after second loss", ok, err)
		}
		observe("healthy", 1, 0)
	}
	deny(firstID, linked, "before-link-repaired")
	resume(second, secondID, secondReplay, "before-send-repaired")
	deny(secondID, secondReplay, "before-send-repaired")
	// Loss of proof permanently prevents a retry even with a matching status.
	exec("UPDATE replay_sessions SET period_run_unstarted_for_id=NULL WHERE id=?", secondReplay)
	evaluate(second, 0, 1)
	resume(retry, id, run.ReplaySessionID, "capacity-repaired")
	deny(id, run.ReplaySessionID, "capacity-repaired")
	var total, attempts int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*),SUM(p.auto_dispatches) FROM period_recordings p
 JOIN replay_sessions r ON r.id=p.replay_session_id WHERE p.camera_id=? AND p.auto_schedule_id IS NOT NULL`, camera).Scan(&total, &attempts); err != nil || total != 3 || attempts != 1 {
		t.Fatal("duplicated work or reset attempt budget", total, attempts, err)
	}

	// A suspended replay must not become permanently inaccessible after the
	// automatic window expires. Explicit requests share one generation and
	// make the prior no-start proof unusable for any later automatic check.
	replaysRepo := replay.New(db)
	winners := 0
	for _, result := range collectControlResults(t, runControlContenders(func(int) (bool, error) {
		_, reserved, err := replaysRepo.ReserveRecovery(ctx, linked, 0)
		return reserved, err
	})) {
		if result.out {
			winners++
		}
	}
	var owned bool
	if err := db.QueryRowContext(ctx, `SELECT capture_generation=1 AND period_run_unstarted_for_id IS NULL
 FROM replay_sessions WHERE id=?`, linked).Scan(&owned); err != nil || winners != 1 || !owned {
		t.Fatal("explicit recovery must own a single generation", winners, owned, err)
	}
	evaluate(first, 0, 1)

	id = reconcile(third, 1)
	run, err = worker.ClaimPeriodRun(ctx, id, "sending", 60)
	if err != nil || !run.Acquired {
		t.Fatal(run, err)
	}
	if ok, err := worker.FinishPeriodRun(ctx, id, "sending", run.ReplaySessionID, false, true, "engine_attempt_uncertain: dispatching"); err != nil || !ok {
		t.Fatal("missing pre-dispatch mark", ok, err)
	}
	observe("unavailable", 1, 1)
	if ok, err := worker.FinishPeriodRun(ctx, id, "sending", run.ReplaySessionID, false, true, "engine_attempt_uncertain: network error"); err != nil || !ok {
		t.Fatal("lost evidence for an uncertain dispatch", ok, err)
	}
	var status string
	if err := db.QueryRowContext(ctx, "SELECT status FROM replay_sessions WHERE id=?", run.ReplaySessionID).Scan(&status); err != nil || status != "pending" {
		t.Fatal("uncertain replay was rewritten", status, err)
	}
	var coverageReason string
	if err := db.QueryRowContext(ctx, `SELECT recovery_reason FROM recording_schedule_runs WHERE schedule_id=? AND scheduled_start=?`, third, start).Scan(&coverageReason); err != nil || coverageReason != "uncertain" {
		t.Fatal("uncertain dispatch recovery reason", coverageReason, err)
	}
}
