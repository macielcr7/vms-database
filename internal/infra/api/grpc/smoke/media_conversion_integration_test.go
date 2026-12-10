//go:build integration

package smoke_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TestSmoke_MediaConversionFencing exercises the gRPC contract against MySQL,
// including two claims with the same second-resolution started_at value.
func TestSmoke_MediaConversionFencing(t *testing.T) {
	addr := strings.TrimSpace(os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:50051"
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := waitForServing(conn, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	catalog := catalogpb.NewVmsDatabaseCatalogServiceClient(conn)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	dvr, err := catalog.CreateDvr(ctx, &catalogpb.CreateDvrRequest{Name: "p02-" + suffix, IpAddress: nextIPv4(), Port: uint32(10000 + time.Now().UnixNano()%50000), Username: "test", Password: "test", Manufacturer: "dahua", Status: commonpb.DvrStatus_DVR_STATUS_ACTIVE, MaxChannels: 4})
	if err != nil {
		t.Fatal(err)
	}
	dvrID := dvr.GetDvr().GetId()
	t.Cleanup(func() { _, _ = catalog.DeleteDvr(context.Background(), &catalogpb.DeleteDvrRequest{DvrId: dvrID}) })
	camera, err := catalog.CreateCamera(ctx, &catalogpb.CreateCameraRequest{DvrId: dvrID, Channel: 1, Name: "p02-" + suffix, StreamType: commonpb.StreamType_STREAM_TYPE_MAIN, Status: commonpb.CameraStatus_CAMERA_STATUS_ACTIVE, RecordingEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	cameraID := camera.GetCamera().GetId()
	t.Cleanup(func() {
		_, _ = catalog.DeleteCamera(context.Background(), &catalogpb.DeleteCameraRequest{CameraId: cameraID})
	})

	for _, kind := range []string{"recording", "replay"} {
		t.Run(kind, func(t *testing.T) {
			create := func() mediaTransition {
				t.Helper()
				now := time.Now().UTC().Truncate(time.Second)
				if kind == "recording" {
					out, err := media.CreateRecording(ctx, &mediapb.CreateRecordingRequest{DvrId: dvrID, CameraId: cameraID, RecordingType: commonpb.RecordingType_RECORDING_TYPE_MANUAL, StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(time.Minute)), DurationSeconds: 60})
					if err != nil {
						t.Fatal(err)
					}
					id := out.GetRecording().GetId()
					t.Cleanup(func() {
						_, _ = media.DeleteRecording(context.Background(), &mediapb.DeleteRecordingRequest{RecordingId: id})
					})
					capture := commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED
					if _, err := media.UpdateRecording(ctx, &mediapb.UpdateRecordingRequest{RecordingId: id, Status: &capture}); err != nil {
						t.Fatal(err)
					}
					return recordingTransition{ctx: ctx, client: media, id: id, started: timestamppb.New(now)}
				}
				out, err := media.CreateReplaySession(ctx, &mediapb.CreateReplaySessionRequest{DvrId: dvrID, CameraId: cameraID, StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(time.Minute))})
				if err != nil {
					t.Fatal(err)
				}
				id := out.GetReplaySession().GetId()
				t.Cleanup(func() {
					_, _ = media.DeleteReplaySession(context.Background(), &mediapb.DeleteReplaySessionRequest{ReplaySessionId: id})
				})
				capture := commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED
				if _, err := media.UpdateReplaySession(ctx, &mediapb.UpdateReplaySessionRequest{ReplaySessionId: id, Status: &capture}); err != nil {
					t.Fatal(err)
				}
				return replayTransition{ctx: ctx, client: media, id: id, started: timestamppb.New(now)}
			}

			pending, queued, converting := commonpb.ConversionStatus_CONVERSION_STATUS_PENDING, commonpb.ConversionStatus_CONVERSION_STATUS_QUEUED, commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING
			completed, failed := commonpb.ConversionStatus_CONVERSION_STATUS_COMPLETED, commonpb.ConversionStatus_CONVERSION_STATUS_FAILED
			zero, one, two, three := uint64(0), uint64(1), uint64(2), uint64(3)
			early := create()
			mustTransition(t, early, converting, &pending, &zero, "", true)
			mustTransition(t, early, completed, &converting, &one, "winner-early.mp4", true)
			mustTransition(t, early, queued, &pending, &zero, "", false)
			mustTransition(t, early, queued, nil, nil, "", false)
			if err := early.staleMetadata(); status.Code(err) != codes.FailedPrecondition {
				t.Fatalf("unguarded metadata update: %v", err)
			}
			assertMedia(t, early, completed, one, "winner-early.mp4")

			retry := create()
			mustTransition(t, retry, converting, &pending, &zero, "", true)
			mustTransition(t, retry, converting, &pending, &zero, "", false)
			mustTransition(t, retry, failed, &converting, &one, "", true)
			mustTransition(t, retry, queued, &failed, nil, "", false)
			mustTransition(t, retry, queued, &failed, &one, "", true)
			mustTransition(t, retry, converting, &queued, &two, "", true)
			mustTransition(t, retry, completed, &converting, &one, "old.mp4", false)
			mustTransition(t, retry, failed, &converting, &one, "", false)
			mustTransition(t, retry, completed, &converting, &three, "winner.mp4", true)
			mustTransition(t, retry, queued, &queued, &two, "", false)
			assertMedia(t, retry, completed, three, "winner.mp4")
		})
	}

	t.Run("replay_capture_failure_and_recovery", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		created, err := media.CreateReplaySession(ctx, &mediapb.CreateReplaySessionRequest{DvrId: dvrID, CameraId: cameraID, StartTime: timestamppb.New(now), EndTime: timestamppb.New(now.Add(time.Minute))})
		if err != nil {
			t.Fatal(err)
		}
		id := created.GetReplaySession().GetId()
		t.Cleanup(func() {
			_, _ = media.DeleteReplaySession(context.Background(), &mediapb.DeleteReplaySessionRequest{ReplaySessionId: id})
		})
		failed := commonpb.ReplayStatus_REPLAY_STATUS_FAILED
		message := "capture failed"
		if out, err := media.UpdateReplaySession(ctx, &mediapb.UpdateReplaySessionRequest{ReplaySessionId: id, Status: &failed, ConversionError: &message}); err != nil || !out.GetUpdated() {
			t.Fatalf("capture failure: %v", err)
		}
		pending := commonpb.ReplayStatus_REPLAY_STATUS_PENDING
		pendingConversion := commonpb.ConversionStatus_CONVERSION_STATUS_PENDING
		empty := ""
		deleted := false
		if out, err := media.UpdateReplaySession(ctx, &mediapb.UpdateReplaySessionRequest{ReplaySessionId: id, Status: &pending, ConversionStatus: &pendingConversion, Mp4FilePath: &empty, ConversionError: &empty, OriginalDeleted: &deleted}); err != nil || !out.GetUpdated() {
			t.Fatalf("capture reset: %v", err)
		}
		out, err := media.GetReplaySession(ctx, &mediapb.GetReplaySessionRequest{ReplaySessionId: id})
		if err != nil || out.GetReplaySession().GetConversionGeneration() != 1 || out.GetReplaySession().GetStatus() != pending {
			t.Fatalf("reset replay: %v %v", out, err)
		}
	})
}

type mediaTransition interface {
	update(commonpb.ConversionStatus, *commonpb.ConversionStatus, *uint64, string) (bool, error)
	get() (commonpb.ConversionStatus, uint64, string, error)
	staleMetadata() error
}
type recordingTransition struct {
	ctx     context.Context
	client  mediapb.VmsDatabaseMediaServiceClient
	id      uint64
	started *timestamppb.Timestamp
}
type replayTransition struct {
	ctx     context.Context
	client  mediapb.VmsDatabaseMediaServiceClient
	id      uint64
	started *timestamppb.Timestamp
}

func (m recordingTransition) update(next commonpb.ConversionStatus, expected *commonpb.ConversionStatus, gen *uint64, target string) (bool, error) {
	req := &mediapb.UpdateRecordingRequest{RecordingId: m.id, ConversionStatus: &next, ExpectedConversionStatus: expected, ExpectedConversionGeneration: gen}
	if next == commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING {
		req.ConversionStartedAt = m.started
	}
	if target != "" {
		req.Mp4FilePath = &target
	}
	out, err := m.client.UpdateRecording(m.ctx, req)
	return out.GetUpdated(), err
}
func (m replayTransition) update(next commonpb.ConversionStatus, expected *commonpb.ConversionStatus, gen *uint64, target string) (bool, error) {
	req := &mediapb.UpdateReplaySessionRequest{ReplaySessionId: m.id, ConversionStatus: &next, ExpectedConversionStatus: expected, ExpectedConversionGeneration: gen}
	if next == commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING {
		req.ConversionStartedAt = m.started
	}
	if target != "" {
		req.Mp4FilePath = &target
	}
	out, err := m.client.UpdateReplaySession(m.ctx, req)
	return out.GetUpdated(), err
}
func (m recordingTransition) staleMetadata() error {
	path, deleted := "stale.mp4", true
	_, err := m.client.UpdateRecording(m.ctx, &mediapb.UpdateRecordingRequest{RecordingId: m.id, Mp4FilePath: &path, OriginalDeleted: &deleted})
	return err
}
func (m replayTransition) staleMetadata() error {
	path, deleted := "stale.mp4", true
	_, err := m.client.UpdateReplaySession(m.ctx, &mediapb.UpdateReplaySessionRequest{ReplaySessionId: m.id, Mp4FilePath: &path, OriginalDeleted: &deleted})
	return err
}
func (m recordingTransition) get() (commonpb.ConversionStatus, uint64, string, error) {
	out, err := m.client.GetRecording(m.ctx, &mediapb.GetRecordingRequest{RecordingId: m.id})
	item := out.GetRecording()
	return item.GetConversionStatus(), item.GetConversionGeneration(), item.GetMp4FilePath(), err
}
func (m replayTransition) get() (commonpb.ConversionStatus, uint64, string, error) {
	out, err := m.client.GetReplaySession(m.ctx, &mediapb.GetReplaySessionRequest{ReplaySessionId: m.id})
	item := out.GetReplaySession()
	return item.GetConversionStatus(), item.GetConversionGeneration(), item.GetMp4FilePath(), err
}
func mustTransition(t *testing.T, m mediaTransition, next commonpb.ConversionStatus, expected *commonpb.ConversionStatus, gen *uint64, target string, success bool) {
	t.Helper()
	updated, err := m.update(next, expected, gen, target)
	if success && (err != nil || !updated) {
		t.Fatalf("transition to %v: updated=%v err=%v", next, updated, err)
	}
	if !success && (updated || status.Code(err) != codes.FailedPrecondition) {
		t.Fatalf("stale transition to %v: updated=%v err=%v", next, updated, err)
	}
}
func assertMedia(t *testing.T, m mediaTransition, want commonpb.ConversionStatus, generation uint64, target string) {
	t.Helper()
	got, gen, path, err := m.get()
	if err != nil || got != want || gen != generation || path != target {
		t.Fatalf("media = (%v, %d, %q, %v), want (%v, %d, %q)", got, gen, path, err, want, generation, target)
	}
}
