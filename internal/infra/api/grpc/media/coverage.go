package media

import (
	"context"
	"errors"

	schedule "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_schedule"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	shared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *MediaHandler) ListRecordingCoverage(ctx context.Context, req *pb.ListRecordingCoverageRequest) (*pb.ListRecordingCoverageResponse, error) {
	if !req.GetFrom().IsValid() || !req.GetTo().IsValid() {
		return nil, status.Error(codes.InvalidArgument, "from and to are required")
	}
	scope, err := shared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.PermissionDenied, "invalid condominium scope")
	}
	if h.ucCoverage.Repo == nil {
		return nil, status.Error(codes.Unavailable, "coverage unavailable")
	}
	filter := ports.CoverageFilter{
		From: req.From.AsTime(), To: req.To.AsTime(),
		CondominiumID: scope, DvrID: req.DvrId, CameraID: req.CameraId,
		PageSize: req.GetPageSize(),
	}
	filter.After, err = decodeCoveragePageToken(req.GetPageToken(), filter)
	if err != nil {
		return nil, shared.InvalidArgument(err)
	}
	result, err := h.ucCoverage.Execute(ctx, filter)
	if errors.Is(err, schedule.ErrInvalidInput) {
		return nil, shared.InvalidArgument(err)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, status.FromContextError(err).Err()
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "coverage query failed")
	}
	out := &pb.ListRecordingCoverageResponse{Truncated: result.Truncated}
	if result.Next != nil && !result.Truncated {
		out.NextPageToken = encodeCoveragePageToken(*result.Next, filter)
	}
	for _, o := range result.Items {
		row := &pb.RecordingCoverageObservation{
			ScheduleId:      o.ScheduleID,
			CondominiumId:   o.CondominiumID,
			CondominiumName: o.CondominiumName,
			DvrId:           o.DvrID,
			DvrName:         o.DvrName,
			CameraId:        o.CameraID,
			CameraName:      o.CameraName,
			State:           o.State,
			RecoveryReason:  o.RecoveryReason,
			ScheduledStart:  timestamppb.New(o.Start),
			ScheduledEnd:    timestamppb.New(o.End),
		}
		if !o.RecoveryCheckedAt.IsZero() {
			row.RecoveryCheckedAt = timestamppb.New(o.RecoveryCheckedAt)
		}
		if !o.RecoveryNextAt.IsZero() {
			row.RecoveryNextAt = timestamppb.New(o.RecoveryNextAt)
		}
		if !o.ObservedAt.IsZero() {
			row.ObservedAt = timestamppb.New(o.ObservedAt)
		}
		for _, g := range o.Gaps {
			row.Gaps = append(row.Gaps, &pb.RecordingCoverageGap{Start: timestamppb.New(g.Start), End: timestamppb.New(g.End)})
		}
		out.Items = append(out.Items, row)
	}
	if proto.Size(out) > 3<<20 {
		return &pb.ListRecordingCoverageResponse{Truncated: true}, nil
	}
	return out, nil
}
