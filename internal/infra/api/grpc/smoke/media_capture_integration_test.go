//go:build integration

package smoke_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestSmoke_MediaCaptureReservations(t *testing.T) {
	conn := newPersistenceSmokeConn(t)
	client := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	catalog := catalogpb.NewVmsDatabaseCatalogServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	dvrID := createSmokeDvrForLease(t, catalog, "media-capture")
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = catalog.DeleteDvr(cleanup, &catalogpb.DeleteDvrRequest{DvrId: dvrID})
	})
	camera, err := catalog.CreateCamera(ctx, &catalogpb.CreateCameraRequest{
		DvrId: dvrID, Channel: 1, Name: "media-capture",
		Status: commonpb.CameraStatus_CAMERA_STATUS_ACTIVE, RecordingEnabled: true,
		StreamType: commonpb.StreamType_STREAM_TYPE_MAIN,
	})
	if err != nil {
		t.Fatal(err)
	}
	cameraID := camera.GetCamera().GetId()
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = catalog.DeleteCamera(cleanup, &catalogpb.DeleteCameraRequest{CameraId: cameraID})
	})

	t.Run("heartbeat_after_lock_and_stop", func(t *testing.T) {
		checkLiveHeartbeat(t, ctx, mediaCaptureFixtureDB(t), client, dvrID, cameraID)
	})
	t.Run("recording_single_successor_and_engine_start", func(t *testing.T) {
		checkRecordingContinuation(t, ctx, mediaCaptureFixtureDB(t), client, dvrID, cameraID)
	})
	t.Run("replay_generation_and_terminal_metadata", func(t *testing.T) {
		checkReplayRecovery(t, ctx, client, dvrID, cameraID)
	})
}

func mediaCaptureFixtureDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires direct access to the disposable MySQL fixture")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func checkLiveHeartbeat(t *testing.T, ctx context.Context, db *sql.DB, client mediapb.VmsDatabaseMediaServiceClient, dvrID, cameraID uint64) {
	t.Helper()
	live, err := client.CreateLiveStreamSession(ctx, &mediapb.CreateLiveStreamSessionRequest{
		DvrId: dvrID, CameraId: cameraID, TtlSeconds: 60,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := live.GetLiveStreamSession().GetSessionId()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var lockedID uint64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM live_stream_sessions WHERE id = ? FOR UPDATE", id).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	type renewal struct {
		response *mediapb.RenewLiveStreamSessionResponse
		err      error
	}
	done := make(chan renewal, 1)
	go func() {
		response, err := client.RenewLiveStreamSession(ctx, &mediapb.RenewLiveStreamSessionRequest{SessionId: id, TtlSeconds: 30})
		done <- renewal{response, err}
	}()
	waitForLiveSessionLock(t, ctx, db)
	timer := time.NewTimer(1100 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var beforeUnlock time.Time
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP()").Scan(&beforeUnlock); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil || got.response.GetLiveStreamSession().GetExpiresAt().AsTime().Before(beforeUnlock.Add(30*time.Second)) {
		t.Fatalf("heartbeat after lock: response=%v err=%v beforeUnlock=%s", got.response, got.err, beforeUnlock)
	}

	expired, err := client.ExpireLiveStreamSession(ctx, &mediapb.ExpireLiveStreamSessionRequest{SessionId: id})
	if err != nil || expired.GetLiveStreamSession().GetSessionId() != id {
		t.Fatalf("stop: %v %v", expired, err)
	}
	// Move the deadline forward to model a stop whose timestamp looks future after a clock correction.
	if _, err := db.ExecContext(ctx, "UPDATE live_stream_sessions SET expires_at = UTC_TIMESTAMP() + INTERVAL 1 MINUTE WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if _, err := client.RenewLiveStreamSession(ctx, &mediapb.RenewLiveStreamSessionRequest{SessionId: id, TtlSeconds: 30}); status.Code(err) != codes.NotFound {
		t.Fatalf("renewing a stopped session: %v", err)
	}
	active, err := client.CheckLiveStreamSessionActive(ctx, &mediapb.CheckLiveStreamSessionActiveRequest{SessionId: id, CameraId: cameraID})
	if err != nil || active.GetActive() {
		t.Fatalf("active stopped session: %v %v", active, err)
	}
}

func waitForLiveSessionLock(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		var waiting bool
		if err := db.QueryRowContext(ctx, `
SELECT EXISTS(
    SELECT 1 FROM information_schema.PROCESSLIST
    WHERE ID <> CONNECTION_ID() AND INFO LIKE '%FROM live_stream_sessions s%' AND INFO LIKE '%FOR UPDATE%'
)
`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-poll.C:
		}
	}
}

func checkRecordingContinuation(t *testing.T, ctx context.Context, db *sql.DB, client mediapb.VmsDatabaseMediaServiceClient, dvrID, cameraID uint64) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	source, err := client.CreateRecording(ctx, &mediapb.CreateRecordingRequest{
		DvrId: dvrID, CameraId: cameraID, RecordingType: commonpb.RecordingType_RECORDING_TYPE_MANUAL,
		StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(2 * time.Minute)), DurationSeconds: 120,
	})
	if err != nil {
		t.Fatal(err)
	}
	id := source.GetRecording().GetId()
	failed := commonpb.RecordingStatus_RECORDING_STATUS_FAILED
	interrupted := "recording_aborted_after_dvr_lease_loss_test"
	if _, err := client.UpdateRecording(ctx, &mediapb.UpdateRecordingRequest{RecordingId: id, Status: &failed, StatusMessage: &interrupted}); err != nil {
		t.Fatal(err)
	}

	reserve := func(id uint64) (*mediapb.ReserveRecordingContinuationResponse, error) {
		return client.ReserveRecordingContinuation(ctx, &mediapb.ReserveRecordingContinuationRequest{RecordingId: id})
	}
	type result struct {
		item *mediapb.ReserveRecordingContinuationResponse
		err  error
	}
	const contenders = 8
	start := make(chan struct{})
	results := make(chan result, contenders)
	for range contenders {
		go func() {
			<-start
			item, err := reserve(id)
			results <- result{item, err}
		}()
	}
	close(start)
	var reservedID uint64
	claimed := 0
	for range contenders {
		out := <-results
		item := out.item.GetRecording()
		if out.err != nil || item.GetId() == 0 || item.GetRootRecordingId() != id {
			t.Fatalf("reservation: %v %v", out.item, out.err)
		}
		if reservedID == 0 {
			reservedID = item.GetId()
		}
		if item.GetId() != reservedID || item.GetContinuationGeneration() != 1 {
			t.Fatalf("expected one stable generation 1 successor, got %v", item)
		}
		if out.item.GetClaimed() {
			claimed++
		}
	}
	var rows int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM recordings WHERE root_recording_id = ?", id).Scan(&rows); err != nil || claimed != 1 || rows != 2 {
		t.Fatalf("reservation race: claims=%d records=%d err=%v", claimed, rows, err)
	}
	// The Gateway died after reserving and before dispatch. Reacquire the same row and path.
	if _, err := db.ExecContext(ctx, "UPDATE recordings SET continuation_start_lease_expires_at = UTC_TIMESTAMP(6) - INTERVAL 1 SECOND WHERE id = ?", reservedID); err != nil {
		t.Fatal(err)
	}
	retry, err := reserve(id)
	child := retry.GetRecording()
	if err != nil || !retry.GetClaimed() || child.GetId() != reservedID || child.GetContinuationGeneration() != 2 {
		t.Fatalf("reclaimed successor: %v %v", retry, err)
	}

	const engineA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const engineB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	processing := commonpb.RecordingStatus_RECORDING_STATUS_PROCESSING
	complete := func(generation uint64, token string, state commonpb.RecordingStatus, message string, wanted bool) {
		t.Helper()
		out, err := client.UpdateRecordingContinuation(ctx, &mediapb.UpdateRecordingContinuationRequest{
			RecordingId: reservedID, ContinuationGeneration: generation, StartToken: token,
			Status: state, StatusMessage: message,
		})
		if err != nil || out.GetChanged() != wanted {
			t.Fatalf("transition gen=%d token=%s status=%s: %v %v", generation, token, state, out, err)
		}
	}
	complete(1, engineA, processing, "", false)
	complete(2, engineA, processing, "", true)
	// Treat the first Engine's reply as lost. A second Engine cannot open the writer.
	complete(2, engineB, processing, "", false)
	alreadyStarted, err := reserve(id)
	if err != nil || alreadyStarted.GetClaimed() || alreadyStarted.GetRecording().GetStatus() != processing {
		t.Fatalf("retry after ambiguous Engine response: %v %v", alreadyStarted, err)
	}
	complete(2, engineB, failed, "stale journal", false)
	// The winner had persisted its journal but restarted before opening the writer.
	complete(2, engineA, failed, "capture_interrupted_by_engine_restart", true)
	complete(2, engineA, commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED, "", false)
	recoveredChild := reservedID
	next, err := reserve(recoveredChild)
	if err != nil || !next.GetClaimed() || next.GetRecording().GetId() == recoveredChild || next.GetRecording().GetRootRecordingId() != id {
		t.Fatalf("continuation after journal recovery: %v %v", next, err)
	}
}

func checkReplayRecovery(t *testing.T, ctx context.Context, client mediapb.VmsDatabaseMediaServiceClient, dvrID, cameraID uint64) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	created, err := client.CreateReplaySession(ctx, &mediapb.CreateReplaySessionRequest{
		DvrId: dvrID, CameraId: cameraID, StartTime: timestamppb.New(now.Add(-time.Minute)), EndTime: timestamppb.New(now),
	})
	if err != nil {
		t.Fatal(err)
	}
	source := created.GetReplaySession()
	id := source.GetId()
	failed := commonpb.ReplayStatus_REPLAY_STATUS_FAILED
	completed := commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED
	update := func(generation uint64, state commonpb.ReplayStatus, frameRate string, accepted, changed bool) {
		t.Helper()
		out, err := client.UpdateReplayCapture(ctx, &mediapb.UpdateReplayCaptureRequest{
			ReplaySessionId: id, CaptureGeneration: generation, Status: state, SourceFrameRate: frameRate,
		})
		if err != nil || out.GetAccepted() != accepted || out.GetChanged() != changed {
			t.Fatalf("capture gen=%d status=%s: %v %v", generation, state, out, err)
		}
	}
	update(0, failed, "", true, true)

	reserve := func(generation uint64) (*mediapb.ReserveReplayRecoveryResponse, error) {
		return client.ReserveReplayRecovery(ctx, &mediapb.ReserveReplayRecoveryRequest{ReplaySessionId: id, ExpectedCaptureGeneration: generation})
	}
	type result struct {
		out *mediapb.ReserveReplayRecoveryResponse
		err error
	}
	first := make(chan result, 1)
	go func() {
		out, err := reserve(0)
		first <- result{out, err}
	}()
	second, err := reserve(0)
	got := <-first
	if got.err != nil || err != nil || got.out.GetReserved() == second.GetReserved() {
		t.Fatalf("concurrent resets: %v %v, %v %v", got.out, got.err, second, err)
	}
	attempt := second.GetReplaySession()
	if attempt.GetCaptureGeneration() != 1 || attempt.GetFilePath() == source.GetFilePath() ||
		attempt.GetFilePath() != got.out.GetReplaySession().GetFilePath() {
		t.Fatalf("expected one distinct attempt path: previous=%v current=%v", source, attempt)
	}
	update(0, completed, "25/1", false, false)
	update(1, completed, "30000/1001", true, true)
	update(1, completed, "24/1", true, false)
	update(1, failed, "", false, false)

	pending := commonpb.ConversionStatus_CONVERSION_STATUS_PENDING
	converting := commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING
	conversionCompleted := commonpb.ConversionStatus_CONVERSION_STATUS_COMPLETED
	previous := attempt.GetConversionGeneration()
	transition := replayTransition{ctx: ctx, client: client, id: id, started: timestamppb.New(now)}
	mustTransition(t, transition, converting, &pending, &previous, "", true)
	current := previous + 1
	mustTransition(t, transition, conversionCompleted, &converting, &current, "replays/winner.mp4", true)
	reset, err := reserve(1)
	if err != nil || reset.GetReserved() {
		t.Fatalf("reset of a completed capture: %v %v", reset, err)
	}
	saved := reset.GetReplaySession()
	if saved.GetStatus() != completed || saved.GetConversionStatus() != conversionCompleted ||
		saved.GetMp4FilePath() != "replays/winner.mp4" || saved.GetSourceFrameRate() != "30000/1001" ||
		saved.GetCaptureGeneration() != 1 || saved.GetFilePath() != attempt.GetFilePath() {
		t.Fatalf("completed replay changed: %v", saved)
	}
}
