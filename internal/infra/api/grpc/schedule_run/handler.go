// Package schedule_run exposes durable recording occurrence commands over gRPC.
package schedule_run

import (
	"context"
	"errors"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	schedulerunpb "github.com/macielcr7/vms-proto-go/gen/database/schedule_run"
)

// Handler translates scheduled occurrence commands to the database port.
type Handler struct {
	schedulerunpb.UnimplementedVmsDatabaseScheduleRunServiceServer
	repo portsmedia.ScheduleRunRepository
}

// NewHandler binds the recording occurrence service to its repository.
func NewHandler(repo portsmedia.ScheduleRunRepository) *Handler {
	return &Handler{repo: repo}
}

// Register registers the recording occurrence service.
func (h *Handler) Register(server *grpc.Server) {
	schedulerunpb.RegisterVmsDatabaseScheduleRunServiceServer(server, h)
}

// ClaimScheduleRun takes a short-lived reservation on the current occurrence.
func (h *Handler) ClaimScheduleRun(ctx context.Context, req *schedulerunpb.ClaimScheduleRunRequest) (*schedulerunpb.ClaimScheduleRunResponse, error) {
	ref, err := parseRun(req.GetRun())
	if err != nil {
		return nil, err
	}
	claim, err := h.repo.Claim(ctx, ref)
	if err != nil {
		return nil, grpcRunError(err)
	}

	var claimStatus schedulerunpb.ScheduleRunClaimStatus
	switch claim.Status {
	case portsmedia.ScheduleRunAcquired:
		claimStatus = schedulerunpb.ScheduleRunClaimStatus_SCHEDULE_RUN_CLAIM_STATUS_ACQUIRED
	case portsmedia.ScheduleRunBusy:
		claimStatus = schedulerunpb.ScheduleRunClaimStatus_SCHEDULE_RUN_CLAIM_STATUS_BUSY
	case portsmedia.ScheduleRunStale:
		claimStatus = schedulerunpb.ScheduleRunClaimStatus_SCHEDULE_RUN_CLAIM_STATUS_STALE
	}
	return &schedulerunpb.ClaimScheduleRunResponse{
		Status:         claimStatus,
		DatabaseTime:   grpcshared.ToTimestamp(claim.DatabaseTime),
		LeaseExpiresAt: grpcshared.ToTimestamp(claim.LeaseExpiresAt),
		ScheduledEnd:   grpcshared.ToTimestamp(claim.ScheduledEnd),
		DvrId:          claim.DvrID,
		CameraId:       claim.CameraID,
		StartTime:      claim.StartTime,
		EndTime:        claim.EndTime,
		DaysOfWeek:     claim.DaysOfWeek,
		Outcome:        outcomeProto(claim.Outcome),
	}, nil
}

// PrepareScheduleRecording assigns or retrieves the recording and renews the reservation.
func (h *Handler) PrepareScheduleRecording(ctx context.Context, req *schedulerunpb.PrepareScheduleRecordingRequest) (*schedulerunpb.PrepareScheduleRecordingResponse, error) {
	ref, err := parseRun(req.GetRun())
	if err != nil {
		return nil, err
	}
	if req.GetRetentionDays() > 3650 {
		return nil, status.Error(codes.InvalidArgument, "invalid retention_days")
	}
	out, err := h.repo.Prepare(ctx, ref, req.GetRetentionDays())
	if err != nil {
		return nil, grpcRunError(err)
	}
	return &schedulerunpb.PrepareScheduleRecordingResponse{
		DatabaseTime:    grpcshared.ToTimestamp(out.DatabaseTime),
		LeaseExpiresAt:  grpcshared.ToTimestamp(out.LeaseExpiresAt),
		RecordingId:     out.RecordingID,
		FilePath:        out.FilePath,
		DurationSeconds: out.DurationSeconds,
		Outcome:         outcomeProto(out.Outcome),
	}, nil
}

// FinishScheduleRun commits the occurrence outcome and the next schedule cursor.
func (h *Handler) FinishScheduleRun(ctx context.Context, req *schedulerunpb.FinishScheduleRunRequest) (*schedulerunpb.FinishScheduleRunResponse, error) {
	ref, err := parseRun(req.GetRun())
	if err != nil {
		return nil, err
	}
	next, err := parseSecond(req.GetNextRunTime())
	if err != nil || !next.After(ref.ScheduledStart) {
		return nil, status.Error(codes.InvalidArgument, "next_run_time must follow scheduled_start")
	}
	var outcome portsmedia.ScheduleRunOutcome
	switch req.GetOutcome() {
	case schedulerunpb.ScheduleRunOutcome_SCHEDULE_RUN_OUTCOME_STARTED:
		outcome = portsmedia.ScheduleRunStarted
	case schedulerunpb.ScheduleRunOutcome_SCHEDULE_RUN_OUTCOME_SKIPPED:
		outcome = portsmedia.ScheduleRunSkipped
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid occurrence outcome")
	}
	reason := strings.TrimSpace(req.GetReason())
	if len(reason) > 64 {
		return nil, status.Error(codes.InvalidArgument, "reason is too long")
	}
	if err := h.repo.Finish(ctx, portsmedia.FinishScheduleRun{Ref: ref, Outcome: outcome, Reason: reason, NextRun: next}); err != nil {
		return nil, grpcRunError(err)
	}
	return &schedulerunpb.FinishScheduleRunResponse{}, nil
}

// ReleaseScheduleRun frees a reservation without removing its recording assignment.
func (h *Handler) ReleaseScheduleRun(ctx context.Context, req *schedulerunpb.ReleaseScheduleRunRequest) (*schedulerunpb.ReleaseScheduleRunResponse, error) {
	ref, err := parseRun(req.GetRun())
	if err != nil {
		return nil, err
	}
	if err := h.repo.Release(ctx, ref); err != nil {
		return nil, grpcRunError(err)
	}
	return &schedulerunpb.ReleaseScheduleRunResponse{}, nil
}

// InitializeScheduleCursor initializes a legacy schedule with an empty cursor.
func (h *Handler) InitializeScheduleCursor(ctx context.Context, req *schedulerunpb.InitializeScheduleCursorRequest) (*schedulerunpb.InitializeScheduleCursorResponse, error) {
	next, err := parseSecond(req.GetNextRunTime())
	if req.GetScheduleId() == 0 || err != nil {
		return nil, status.Error(codes.InvalidArgument, "schedule_id and next_run_time are required")
	}
	updated, err := h.repo.InitializeCursor(ctx, req.GetScheduleId(), next)
	if err != nil {
		return nil, grpcRunError(err)
	}
	return &schedulerunpb.InitializeScheduleCursorResponse{Updated: updated}, nil
}

func parseRun(run *schedulerunpb.ScheduleRunRef) (portsmedia.ScheduleRunRef, error) {
	start, err := parseSecond(run.GetScheduledStart())
	token := run.GetAttemptToken()
	if err != nil || run.GetScheduleId() == 0 || !validToken(token) {
		return portsmedia.ScheduleRunRef{}, status.Error(codes.InvalidArgument, "schedule_id, scheduled_start and attempt_token are required")
	}
	return portsmedia.ScheduleRunRef{ScheduleID: run.GetScheduleId(), ScheduledStart: start, AttemptToken: token}, nil
}

func parseSecond(ts *timestamppb.Timestamp) (time.Time, error) {
	if ts == nil || ts.CheckValid() != nil || ts.GetNanos() != 0 {
		return time.Time{}, status.Error(codes.InvalidArgument, "a timestamp at second precision is required")
	}
	return ts.AsTime().UTC(), nil
}

func validToken(token string) bool {
	if token == "" || len(token) > 64 {
		return false
	}
	for _, char := range token {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '-' || char == '_') {
			return false
		}
	}
	return true
}

func outcomeProto(outcome portsmedia.ScheduleRunOutcome) schedulerunpb.ScheduleRunOutcome {
	switch outcome {
	case portsmedia.ScheduleRunStarted:
		return schedulerunpb.ScheduleRunOutcome_SCHEDULE_RUN_OUTCOME_STARTED
	case portsmedia.ScheduleRunSkipped:
		return schedulerunpb.ScheduleRunOutcome_SCHEDULE_RUN_OUTCOME_SKIPPED
	default:
		return schedulerunpb.ScheduleRunOutcome_SCHEDULE_RUN_OUTCOME_UNSPECIFIED
	}
}

func grpcRunError(err error) error {
	switch {
	case errors.Is(err, portsmedia.ErrScheduleRunOwnership):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
