//go:build integration

package smoke_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	common "github.com/macielcr7/vms-database/internal/domain/repository/common"
	media "github.com/macielcr7/vms-database/internal/domain/repository/media"
	period "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
	runs "github.com/macielcr7/vms-database/internal/infra/repository/media/period_run/mysql"
)

func TestMySQLTimelineRecovery(t *testing.T) {
	db := controlContentionFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	condo, dvr, camera := seedLiveScope(t, db)
	repo := period.New(db)
	worker := runs.New(db)
	start := time.Date(2025, 11, 1, 23, 59, 0, 0, time.UTC)
	request := media.PeriodRecordingCreateParams{DvrID: dvr, CameraID: camera, CondominiumID: condo, UserID: 1, Assisted: true, StartTime: start, EndTime: start.Add(2 * time.Minute), ReleaseAt: start.Add(3 * time.Minute)}
	if _, err := repo.Create(ctx, request); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("inactive camera %v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE cameras c JOIN dvrs d ON c.dvr_id=d.id SET c.status='active',d.status='active' WHERE c.id=?", camera); err != nil {
		t.Fatal(err)
	}
	wrong := request
	wrong.CondominiumID++
	if _, err := repo.Create(ctx, wrong); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("scope %v", err)
	}
	const n = 12
	var ids [n]uint64
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			item, err := repo.Create(ctx, request)
			if err != nil {
				t.Errorf("reserve %v", err)
				return
			}
			ids[i] = item.ID
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id == 0 || id != ids[0] {
			t.Fatalf("different reservations %v", ids)
		}
	}
	legacy := request
	legacy.Assisted = false
	if got, err := repo.Create(ctx, legacy); err != nil || got.ID != ids[0] {
		t.Fatalf("other entry point %+v %v", got, err)
	}
	other := request
	other.StartTime = start.Add(time.Second)
	if _, err := repo.Create(ctx, other); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("overlap %v", err)
	}
	for delta, want := range map[time.Duration]uint64{time.Minute: 1, 2 * time.Minute: 0} {
		low := start.Add(delta)
		_, total, err := repo.List(ctx, media.PeriodRecordingListFilter{CameraID: camera, Window: &media.TimeWindow{From: low, To: low.Add(time.Minute)}}, common.Pagination{Page: 1, PerPage: 20})
		if err != nil || total != want {
			t.Fatalf("list %d want %d err %v", total, want, err)
		}
	}
	first, err := worker.ClaimPeriodRun(ctx, ids[0], "worker", 60)
	if err != nil || !first.Acquired || first.ReplaySessionID == 0 {
		t.Fatalf("claim %+v %v", first, err)
	}
	ok, err := worker.FinishPeriodRun(ctx, ids[0], "worker", first.ReplaySessionID, false, true, "engine_attempt_uncertain: dispatching")
	if err != nil || !ok {
		t.Fatalf("dispatch %v", err)
	}
	if _, err = db.ExecContext(ctx, "UPDATE period_recordings SET run_lease_expires_at=UTC_TIMESTAMP()-INTERVAL 1 SECOND WHERE id=?", ids[0]); err != nil {
		t.Fatal(err)
	}
	next, err := worker.ClaimPeriodRun(ctx, ids[0], "other", 60)
	if err != nil || next.Acquired || next.PeriodStatus != "failed" {
		t.Fatalf("unexpected retry %+v %v", next, err)
	}
	if got, err := repo.Create(ctx, request); err != nil || got.ID != ids[0] || got.ReplaySessionID != first.ReplaySessionID {
		t.Fatalf("lost response %+v %v", got, err)
	}
	var count int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM replay_sessions WHERE camera_id=?", camera).Scan(&count); err != nil || count != 1 {
		t.Fatalf("replays %d %v", count, err)
	}
	other.StartTime = request.EndTime
	other.EndTime = other.StartTime.Add(time.Minute)
	other.ReleaseAt = other.EndTime.Add(time.Minute)
	late, err := repo.Create(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	insertRPCFixture(t, db, "INSERT INTO recordings(camera_id,dvr_id,file_name,file_path,start_time,end_time,status) VALUES(?,?,'late.mp4','late.mp4',?,?,'completed')", camera, dvr, other.StartTime, other.EndTime)
	changed, err := worker.ClaimPeriodRun(ctx, late.ID, "late", 60)
	if err != nil || changed.Acquired || changed.PeriodStatus != "failed" {
		t.Fatalf("late media %+v %v", changed, err)
	}
	other.StartTime = other.StartTime.Add(time.Second)
	if _, err := repo.Create(ctx, other); !errors.Is(err, common.ErrConflict) {
		t.Fatalf("existing media %v", err)
	}
}
