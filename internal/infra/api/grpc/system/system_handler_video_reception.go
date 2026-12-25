package system

import (
	"context"
	"database/sql"
	"errors"

	devicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	pb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func receptionScope(c *commonpb.RequestContext) (uint64, error) {
	if c.GetSourceService() != "vms-gateway" || c.GetUserId() == 0 {
		return 0, status.Error(codes.PermissionDenied, "authenticated Gateway user is required")
	}
	scope, err := grpcshared.ResolveCondominiumScope(c, 0)
	if err != nil {
		return 0, status.Error(codes.PermissionDenied, "invalid condominium scope")
	}
	return scope, nil
}

func receptionError(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	case errors.Is(err, devicehealth.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, "invalid video reception request")
	case errors.Is(err, devicehealth.ErrReceptionUnavailable):
		return status.Error(codes.Unavailable, "video reception unavailable")
	case errors.Is(err, sql.ErrNoRows):
		return status.Error(codes.NotFound, "camera not found")
	default:
		return status.Error(codes.Internal, "video reception operation failed")
	}
}

// ReportVideoReception accepts only per-window counts from a signed-in operator.
func (h *SystemHandler) ReportVideoReception(ctx context.Context, req *pb.ReportVideoReceptionRequest) (*pb.ReportVideoReceptionResponse, error) {
	scope, err := receptionScope(req.GetContext())
	if err != nil {
		return nil, err
	}
	if len(req.Items) > domain.MaxReceptionBatch {
		return nil, receptionError(ctx, devicehealth.ErrInvalidInput)
	}
	items := make([]domain.ReceptionSample, 0, len(req.Items))
	for _, v := range req.Items {
		if !v.GetObservedAt().IsValid() {
			return nil, receptionError(ctx, devicehealth.ErrInvalidInput)
		}
		items = append(items, domain.ReceptionSample{
			SessionID: v.SessionId, CameraID: v.CameraId, Profile: v.Profile, Received: v.Received,
			Lost: v.Lost, DurationMS: v.DurationMs, ObservedAt: v.ObservedAt.AsTime().UTC(),
		})
	}
	accepted, err := h.ucReportReception.Execute(ctx, req.Context.UserId, scope, items)
	if err != nil {
		return nil, receptionError(ctx, err)
	}
	return &pb.ReportVideoReceptionResponse{Accepted: accepted}, nil
}

// ListVideoReception returns bounded hourly totals without receiver identifiers.
func (h *SystemHandler) ListVideoReception(ctx context.Context, req *pb.ListVideoReceptionRequest) (*pb.ListVideoReceptionResponse, error) {
	scope, err := receptionScope(req.GetContext())
	if err != nil {
		return nil, err
	}
	history, err := h.ucListReception.Execute(ctx, req.CameraId, scope, req.Days)
	if err != nil {
		return nil, receptionError(ctx, err)
	}
	out := &pb.ListVideoReceptionResponse{AlertOpen: history.AlertOpen, Items: make([]*pb.VideoReceptionHour, 0, len(history.Items))}
	for _, v := range history.Items {
		out.Items = append(out.Items, &pb.VideoReceptionHour{
			HourStart: timestamppb.New(v.HourStart), LastObservedAt: timestamppb.New(v.LastObservedAt), Profile: v.Profile,
			Windows: v.Windows, Received: v.Received, Lost: v.Lost, LossWindows: v.LossWindows,
		})
	}
	return out, nil
}
