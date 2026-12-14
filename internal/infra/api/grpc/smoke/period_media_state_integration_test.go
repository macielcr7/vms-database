//go:build integration

package smoke_test

import (
	"context"
	"testing"
	"time"

	common "github.com/macielcr7/vms-database/internal/domain/repository/common"
	media "github.com/macielcr7/vms-database/internal/domain/repository/media"
	period "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
)

func TestMySQLPeriodMediaState(t *testing.T) {
	db := controlContentionFixture(t)
	ctx := t.Context()
	condo, dvr, camera := seedLiveScope(t, db)
	_, otherDVR, otherCamera := seedLiveScope(t, db)
	if _, err := db.ExecContext(ctx, `UPDATE dvrs SET status='active' WHERE id IN (?,?)`, dvr, otherDVR); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE cameras SET status='active',recording_enabled=1 WHERE id IN (?,?)`, camera, otherCamera); err != nil {
		t.Fatal(err)
	}

	repo := period.New(db)
	now := time.Now().UTC().Truncate(time.Second).Add(-2 * time.Hour)
	created, err := repo.Create(ctx, media.PeriodRecordingCreateParams{
		DvrID: dvr, CameraID: camera, CondominiumID: condo,
		StartTime: now, EndTime: now.Add(time.Minute), ReleaseAt: now.Add(2 * time.Minute),
	})
	if err != nil || created.MediaState != "not_started" {
		t.Fatalf("Create() media state=%q err=%v, want not_started", created.MediaState, err)
	}

	addPeriod := func(at time.Time, dvrID, cameraID uint64, status, message string) uint64 {
		t.Helper()
		return insertRPCFixture(t, db, `INSERT INTO period_recordings
(dvr_id,camera_id,start_time,end_time,release_at,status,status_message)
VALUES(?,?,?,?,?,?,?)`, dvrID, cameraID, at, at.Add(time.Minute), at.Add(2*time.Minute), status, message)
	}
	addReplay := func(at time.Time, dvrID, cameraID uint64, status, conversion string, mp4Path any, mp4Size int64, duration float64, originalDeleted bool, captureGeneration, unstartedFor uint64, conversionError string) uint64 {
		t.Helper()
		return insertRPCFixture(t, db, `INSERT INTO replay_sessions
(dvr_id,camera_id,start_time,end_time,status,conversion_status,mp4_file_path,mp4_file_size,mp4_duration_seconds,
 original_deleted,capture_generation,period_run_unstarted_for_id,conversion_error)
VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, dvrID, cameraID, at, at.Add(time.Minute), status, conversion,
			mp4Path, mp4Size, duration, originalDeleted, captureGeneration, unstartedFor, conversionError)
	}
	link := func(periodID, replayID uint64) {
		t.Helper()
		if _, err := db.ExecContext(ctx, "UPDATE period_recordings SET replay_session_id=? WHERE id=?", replayID, periodID); err != nil {
			t.Fatal(err)
		}
	}

	states := map[uint64]string{created.ID: "not_started"}
	broken := addPeriod(now.Add(10*time.Minute), dvr, camera, "completed", "replay_started")
	failedReplay := addReplay(now.Add(10*time.Minute), dvr, camera, "failed", "pending", nil, 0, 0, false, 1, 0, "capture_failed")
	link(broken, failedReplay)
	states[broken] = "capture_failed"

	blocked := addPeriod(now.Add(20*time.Minute), dvr, camera, "failed", "automatic_recovery_storage_unavailable")
	states[blocked] = "blocked"

	pending := addPeriod(now.Add(30*time.Minute), dvr, camera, "processing", "starting_replay")
	pendingReplay := addReplay(now.Add(30*time.Minute), dvr, camera, "pending", "pending", nil, 0, 0, false, 0, pending, "")
	link(pending, pendingReplay)
	states[pending] = "pending"

	wrongScope := addPeriod(now.Add(40*time.Minute), otherDVR, otherCamera, "completed", "replay_started")
	wrongReplay := addReplay(now.Add(40*time.Minute), dvr, camera, "completed", "completed", "replays/wrong-scope.mp4", 1024, 60, false, 1, 0, "")
	link(wrongScope, wrongReplay)
	states[wrongScope] = "review"

	missingMP4 := addPeriod(now.Add(50*time.Minute), dvr, camera, "completed", "replay_started")
	missingReplay := addReplay(now.Add(50*time.Minute), dvr, camera, "completed", "completed", nil, 0, 60, false, 1, 0, "")
	link(missingMP4, missingReplay)
	states[missingMP4] = "review"

	removed := addPeriod(now.Add(60*time.Minute), dvr, camera, "completed", "replay_started")
	removedReplay := addReplay(now.Add(60*time.Minute), dvr, camera, "completed", "completed", nil, 0, 60, true, 1, 0, "")
	link(removed, removedReplay)
	states[removed] = "removed"

	alerted := addPeriod(now.Add(70*time.Minute), dvr, camera, "completed", "replay_started")
	alertedReplay := addReplay(now.Add(70*time.Minute), dvr, camera, "completed", "completed", "replays/alerted.mp4", 1024, 60, false, 1, 0, "")
	link(alerted, alertedReplay)
	if _, err := db.ExecContext(ctx, `INSERT INTO system_alerts
(alert_type,severity,title,message,source,resource_type,resource_id,resolved)
VALUES('MEDIA_MISSING','high','missing media','fixture warning','vms-convert','replay',?,0)`, alertedReplay); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), `DELETE FROM system_alerts WHERE resource_type='replay' AND resource_id=?`, alertedReplay); err != nil {
			t.Error(err)
		}
	})
	states[alerted] = "review"

	newGeneration := addPeriod(now.Add(80*time.Minute), dvr, camera, "failed", "automatic_recovery_storage_unavailable")
	newGenerationReplay := addReplay(now.Add(80*time.Minute), dvr, camera, "completed", "completed", "replays/new-generation.mp4", 2048, 60, false, 1, 0, "")
	link(newGeneration, newGenerationReplay)
	states[newGeneration] = "available"

	for periodID, want := range states {
		got, err := repo.Get(ctx, periodID)
		if err != nil || string(got.MediaState) != want {
			t.Fatalf("Get(%d) media state=%q want %q err=%v", periodID, got.MediaState, want, err)
		}
	}

	items, total, err := repo.List(ctx, media.PeriodRecordingListFilter{DvrID: dvr}, common.Pagination{Page: 1, PerPage: 100})
	if err != nil {
		t.Fatal(err)
	}
	if total < uint64(len(states)-1) {
		t.Fatalf("List() total=%d want at least %d", total, len(states)-1)
	}
	listed := make(map[uint64]string, len(items))
	for _, item := range items {
		listed[item.ID] = string(item.MediaState)
	}
	for periodID, want := range states {
		if periodID == wrongScope {
			continue
		}
		if got := listed[periodID]; got != want {
			t.Fatalf("List() media state for %d=%q want %q", periodID, got, want)
		}
	}
}
