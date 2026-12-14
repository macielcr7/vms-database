package system

import (
	"context"
	"errors"

	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ReportDeviceVideoQuality keeps negative samples away from older servers
// that would interpret every call as proof of connectivity.
func (h *SystemHandler) ReportDeviceVideoQuality(ctx context.Context, req *systempb.ReportDeviceConnectivityRequest) (*systempb.ReportDeviceConnectivityResponse, error) {
	if req.GetQuality() == nil {
		return nil, status.Error(codes.InvalidArgument, "quality is required")
	}
	return h.ReportDeviceConnectivity(ctx, req)
}

// ReportDeviceConnectivity records a signal forwarded by the internal engine route.
func (h *SystemHandler) ReportDeviceConnectivity(ctx context.Context, req *systempb.ReportDeviceConnectivityRequest) (*systempb.ReportDeviceConnectivityResponse, error) {
	if req == nil || req.GetObservedAt().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "valid observed_at is required")
	}
	if req.GetContext().GetSourceService() != "vms-engine" {
		return nil, status.Error(codes.PermissionDenied, "engine source is required")
	}
	scope, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	signal := portssystem.DeviceSignal{
		DvrID: req.GetDvrId(), CondominiumID: scope,
		CameraID: req.CameraId, Channel: req.Channel, ObservedAt: req.GetObservedAt().AsTime(),
	}
	if q := req.GetQuality(); q != nil {
		signal.Quality = &domainsystem.VideoQuality{
			State: q.GetState(), Profile: q.GetProfile(), Mode: q.GetMode(), FPS: q.GetFps(),
			BitrateKbps: q.GetBitrateKbps(), DroppedPackets: q.GetDroppedPackets(), WindowMS: q.GetWindowMs(),
		}
	}
	count, err := h.ucReportConnectivity.Execute(ctx, signal)
	switch {
	case errors.Is(err, usecasedevicehealth.ErrInvalidInput):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, portscommon.ErrNotFound):
		return nil, status.Error(codes.NotFound, "active device or channel not found")
	case errors.Is(err, portscommon.ErrConflict):
		return nil, status.Error(codes.FailedPrecondition, "observation outside database time window")
	case err != nil:
		return nil, status.Error(codes.Internal, "failed to report connectivity")
	}
	return &systempb.ReportDeviceConnectivityResponse{ResolvedCount: count}, nil
}
