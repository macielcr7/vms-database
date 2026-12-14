//go:build integration

package smoke_test

import (
	"strings"
	"testing"
	"time"

	grpcmedia "github.com/macielcr7/vms-database/internal/infra/api/grpc/media"
	schedulemysql "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_schedule/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLScheduleTimeline(t *testing.T) {
	db := controlContentionFixture(t)
	condo, dvr, camera := seedLiveScope(t, db)
	otherCondo, otherDVR, otherCamera := seedLiveScope(t, db)
	h := grpcmedia.NewMediaHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, schedulemysql.New(db), nil, nil, nil)
	from := time.Date(2026, 6, 12, 15, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	addSchedule := func() uint64 {
		t.Helper()
		return insertRPCFixture(t, db, "INSERT INTO recording_schedules (dvr_id,camera_id,schedule_name) VALUES (?,?,'timeline')", dvr, camera)
	}
	empty, busy, regular := addSchedule(), addSchedule(), addSchedule()
	addRecording := func(dvrID, cameraID uint64) uint64 {
		t.Helper()
		return insertRPCFixture(t, db, "INSERT INTO recordings (dvr_id,camera_id,schedule_id,file_name,file_path,start_time,end_time,status) VALUES (?,?,?,'clip.dav','clip.dav',?,?,'completed')",
			dvrID, cameraID, regular, from, to)
	}
	local, foreign := addRecording(dvr, camera), addRecording(otherDVR, otherCamera)
	addRun := func(schedule uint64, start time.Time, recording, outcome, reason any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), "INSERT INTO recording_schedule_runs (schedule_id,scheduled_start,schedule_version,owner_token,recording_id,outcome,outcome_reason) VALUES (?,?,REPEAT('a',64),'private-test-value',?,?,?)", schedule, start, recording, outcome, reason); err != nil {
			t.Fatal(err)
		}
	}
	addRun(regular, from.Add(-time.Second), nil, nil, nil)
	addRun(regular, from, local, "started", nil)
	addRun(regular, from.Add(time.Minute), foreign, "skipped", "private-test-value")
	addRun(regular, from.Add(2*time.Minute), nil, "skipped", "camera_not_recordable")
	addRun(regular, from.Add(3*time.Minute), nil, nil, nil)
	addRun(regular, to, nil, nil, nil)
	for i := range 34 {
		addRun(busy, from.Add(time.Duration(i)*time.Minute), nil, nil, nil)
	}
	req := &mediapb.ListRecordingSchedulesRequest{
		Context:  &commonpb.RequestContext{RoleId: 4, CondominiumId: condo},
		CameraId: camera, Page: 1, PerPage: 2, Sort: "id", Order: "desc",
	}
	list := func() *mediapb.ListRecordingSchedulesResponse {
		t.Helper()
		out, err := h.ListRecordingSchedules(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if r := list(); r.GetTotal() != 3 || len(r.Items) != 2 || r.TimeWindowApplied || len(r.Items[0].Runs) > 0 {
		t.Fatalf("legacy listing: %v", r)
	}
	req.From, req.To = timestamppb.New(from), timestamppb.New(to)
	r := list()
	if r.Total != 3 || len(r.Items) != 2 || !r.TimeWindowApplied || r.Items[0].Id != regular || r.Items[1].Id != busy || strings.Contains(r.String(), "private-test-value") {
		t.Fatalf("schedule page: %v", r)
	}
	runs := r.Items[0].Runs
	if len(runs) != 4 || r.Items[0].RunsTruncated || runs[0].Outcome != nil ||
		runs[1].GetOutcome() != "skipped" || runs[1].GetOutcomeReason() != "camera_not_recordable" ||
		runs[2].RecordingId != nil || runs[2].OutcomeReason != nil ||
		runs[3].GetRecordingId() != local || runs[3].GetOutcome() != "started" || !runs[3].ScheduledStart.AsTime().Equal(from) {
		t.Fatalf("unexpected runs: %v", runs)
	}
	if len(r.Items[1].Runs) != 32 || !r.Items[1].RunsTruncated || !r.Items[1].Runs[31].ScheduledStart.AsTime().Equal(from.Add(2*time.Minute)) {
		t.Fatalf("unexpected truncation: %v", r.Items[1])
	}
	req.Page = 2
	if r := list(); r.Total != 3 || len(r.Items) != 1 || r.Items[0].Id != empty || len(r.Items[0].Runs) != 0 || r.Items[0].RunsTruncated {
		t.Fatalf("expected empty schedule on second page: %v", r)
	}
	req.Page = 1
	req.From = timestamppb.New(from.Add(time.Nanosecond))
	if r := list(); len(r.Items[0].Runs) != 3 {
		t.Fatalf("fractional lower bound: %v", r.Items[0])
	}
	req.Context.CondominiumId = otherCondo
	if r := list(); r.Total != 0 || len(r.Items) != 0 || !r.TimeWindowApplied {
		t.Fatalf("other condominium received a schedule: %v", r)
	}
	req.Context.CondominiumId = condo
	req.CameraId = 0
	if _, err := h.ListRecordingSchedules(t.Context(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing camera: %v", err)
	}
	req.CameraId, req.From = camera, timestamppb.New(from.Add(-time.Second))
	if _, err := h.ListRecordingSchedules(t.Context(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("excessive interval: %v", err)
	}
	req.Context.CondominiumId, req.From, req.To = 0, nil, nil
	if _, err := h.ListRecordingSchedules(t.Context(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("missing condominium scope: %v", err)
	}
}
