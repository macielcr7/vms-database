//go:build integration

package smoke_test

import (
	"testing"
	"time"

	grpcmedia "github.com/macielcr7/vms-database/internal/infra/api/grpc/media"
	recordingmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/recording/mysql"
	replaymysql "github.com/macielcr7/vms-database/internal/infra/repository/media/replay_session/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLMediaTimeWindow(t *testing.T) {
	db := controlContentionFixture(t)
	condo, dvr, camera := seedLiveScope(t, db)
	other := insertRPCFixture(t, db, "INSERT INTO cameras (dvr_id, channel, name) VALUES (?, 2, 'other')", dvr)
	h := grpcmedia.NewMediaHandler(nil, nil, recordingmysql.New(db), replaymysql.New(db), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	from := time.Date(2026, 6, 12, 15, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	scope := &commonpb.RequestContext{RoleId: 4, CondominiumId: condo}
	for _, table := range []string{"recordings", "replay_sessions"} {
		t.Run(table, func(t *testing.T) {
			seed := func(id uint64, start, end time.Time) uint64 {
				t.Helper()
				return insertRPCFixture(t, db, "INSERT INTO "+table+
					" (dvr_id,camera_id,file_name,file_path,start_time,end_time,status) VALUES (?,?,'clip.dav','clip.dav',?,?,'completed')",
					dvr, id, start, end)
			}
			seed(camera, from.Add(-time.Hour), from)
			before := seed(camera, from.Add(-48*time.Hour), from.Add(time.Second))
			first := seed(camera, from, to)
			second := seed(camera, from, to.Add(time.Minute))
			if _, err := db.ExecContext(t.Context(), "UPDATE "+table+" SET mp4_duration_seconds=3540.75 WHERE id=?", second); err != nil {
				t.Fatal(err)
			}
			checkMeasurement := func(id uint64, seconds float32) {
				t.Helper()
				if (id == second && seconds != 3540.75) || (id != second && seconds != 0) {
					t.Fatalf("unexpected MP4 measurement for id %d: %v", id, seconds)
				}
			}
			boundary := seed(camera, to, to.Add(time.Hour))
			seed(other, from, to)

			// Both APIs use the same default start_time DESC, id DESC ordering.
			list := func(ctx *commonpb.RequestContext, cameraID uint64, start, end *timestamppb.Timestamp, page uint32, query string) (uint64, uint64, bool, error) {
				t.Helper()
				if table == "recordings" {
					r, err := h.ListRecordings(t.Context(), &mediapb.ListRecordingsRequest{
						Context: ctx, CameraId: cameraID, From: start, To: end, PerPage: 1, Page: page, Query: query,
					})
					if len(r.GetItems()) == 0 {
						return 0, r.GetTotal(), r.GetTimeWindowApplied(), err
					}
					checkMeasurement(r.Items[0].Id, r.Items[0].GetMp4DurationSeconds())
					return r.Items[0].Id, r.Total, r.TimeWindowApplied, err
				}
				r, err := h.ListReplaySessions(t.Context(), &mediapb.ListReplaySessionsRequest{
					Context: ctx, CameraId: cameraID, From: start, To: end, PerPage: 1, Page: page, Query: query,
				})
				if len(r.GetItems()) == 0 {
					return 0, r.GetTotal(), r.GetTimeWindowApplied(), err
				}
				checkMeasurement(r.Items[0].Id, r.Items[0].GetMp4DurationSeconds())
				return r.Items[0].Id, r.Total, r.TimeWindowApplied, err
			}
			a, b := timestamppb.New(from), timestamppb.New(to)
			for i, want := range []uint64{second, first, before, 0} {
				id, total, applied, err := list(scope, camera, a, b, uint32(i+1), "clip")
				if err != nil || !applied || total != 3 || id != want {
					t.Fatalf("page %d got id=%d want=%d total=%d applied=%t err=%v", i+1, id, want, total, applied, err)
				}
			}
			if id, total, applied, err := list(scope, camera, nil, nil, 1, ""); err != nil || applied || total != 5 || id != boundary {
				t.Fatalf("legacy listing: id=%d total=%d applied=%t err=%v", id, total, applied, err)
			}
			// The contract accepts nanoseconds, while SQL stores whole seconds.
			fractional := timestamppb.New(from.Add(time.Nanosecond))
			if id, total, applied, err := list(scope, camera, a, fractional, 1, ""); err != nil || !applied || total != 3 || id != second {
				t.Fatalf("fractional boundary: id=%d total=%d applied=%t err=%v", id, total, applied, err)
			}
			outside := &commonpb.RequestContext{RoleId: 4, CondominiumId: condo + 1}
			if id, total, applied, err := list(outside, camera, a, b, 1, ""); err != nil || !applied || total != 0 || id != 0 {
				t.Fatalf("outside scope: id=%d total=%d applied=%t err=%v", id, total, applied, err)
			}
			if id, total, applied, err := list(scope, camera, a, timestamppb.New(from.Add(24*time.Hour)), 1, "absent"); err != nil || !applied || total != 0 || id != 0 {
				t.Fatalf("24-hour window with text filter: id=%d total=%d applied=%t err=%v", id, total, applied, err)
			}
			for _, invalid := range []struct {
				camera uint64
				a, b   *timestamppb.Timestamp
			}{
				{0, a, b}, {camera, a, nil}, {camera, nil, b}, {camera, a, a}, {camera, b, a},
				{camera, a, timestamppb.New(from.Add(24*time.Hour + time.Nanosecond))},
				{camera, &timestamppb.Timestamp{Seconds: a.Seconds, Nanos: -1}, b},
			} {
				if _, _, _, err := list(scope, invalid.camera, invalid.a, invalid.b, 1, ""); status.Code(err) != codes.InvalidArgument {
					t.Fatalf("invalid request %+v: %v", invalid, err)
				}
			}
		})
	}
}
