package period_run

import (
	"context"
	"errors"

	periodrun "github.com/macielcr7/vms-database/internal/application/usecase/media/period_run"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	periodrunpb "github.com/macielcr7/vms-proto-go/gen/database/period_run"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	periodrunpb.UnimplementedVmsDatabasePeriodRunServiceServer
	service periodrun.Service
}

func NewHandler(repo portsmedia.PeriodRunRepository) *Handler {
	return &Handler{service: periodrun.Service{Repo: repo}}
}

func mapError(err error) error {
	if errors.Is(err, periodrun.ErrInvalidInput) {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	if err != nil {
		return status.Error(codes.Internal, err.Error())
	}
	return nil
}

func (h *Handler) ListDuePeriodRuns(ctx context.Context, req *periodrunpb.ListDuePeriodRunsRequest) (*periodrunpb.ListDuePeriodRunsResponse, error) {
	due, err := h.service.ListDue(ctx, req.GetLimit())
	if err != nil {
		return nil, mapError(err)
	}
	return &periodrunpb.ListDuePeriodRunsResponse{
		PeriodRecordingIds: due.IDs, OldestDueAgeSeconds: due.OldestDueAgeSeconds,
	}, nil
}

func (h *Handler) SchedulePeriodRun(ctx context.Context, req *periodrunpb.SchedulePeriodRunRequest) (*periodrunpb.SchedulePeriodRunResponse, error) {
	ok, err := h.service.Schedule(ctx, req.GetPeriodRecordingId())
	if err != nil {
		return nil, mapError(err)
	}
	return &periodrunpb.SchedulePeriodRunResponse{Scheduled: ok}, nil
}

func (h *Handler) ClaimPeriodRun(ctx context.Context, req *periodrunpb.ClaimPeriodRunRequest) (*periodrunpb.ClaimPeriodRunResponse, error) {
	out, err := h.service.Claim(ctx, req.GetPeriodRecordingId(), req.GetOwnerToken(), req.GetTtlSeconds())
	if err != nil {
		return nil, mapError(err)
	}
	response := &periodrunpb.ClaimPeriodRunResponse{
		Acquired: out.Acquired, PeriodStatus: out.PeriodStatus, PeriodRecordingId: out.ID,
		DvrId: out.DvrID, CameraId: out.CameraID, UserId: out.UserID,
		ReplaySessionId: out.ReplaySessionID, ReplayFilePath: out.ReplayFilePath, ReplayStatus: out.ReplayStatus,
		ReplayProvenUnstarted: &out.ReplayProvenUnstarted,
		AutoRecoveryChannel:   out.AutoRecoveryChannel,
	}
	if !out.StartTime.IsZero() {
		response.StartTime = timestamppb.New(out.StartTime.UTC())
	}
	if !out.EndTime.IsZero() {
		response.EndTime = timestamppb.New(out.EndTime.UTC())
	}
	if !out.ReleaseAt.IsZero() {
		response.ReleaseAt = timestamppb.New(out.ReleaseAt.UTC())
	}
	return response, nil
}

func (h *Handler) FinishPeriodRun(ctx context.Context, req *periodrunpb.FinishPeriodRunRequest) (*periodrunpb.FinishPeriodRunResponse, error) {
	ok, err := h.service.Finish(ctx, req.GetPeriodRecordingId(), req.GetOwnerToken(), req.GetExpectedReplaySessionId(), req.GetFailed(), req.GetMarkEngineAttempt(), req.GetMessage())
	if err != nil {
		return nil, mapError(err)
	}
	return &periodrunpb.FinishPeriodRunResponse{Updated: ok}, nil
}
