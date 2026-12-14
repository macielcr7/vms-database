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

// ReportDeviceStorage records observations forwarded by the engine route.
func (h *SystemHandler) ReportDeviceStorage(ctx context.Context, req *systempb.ReportDeviceStorageRequest) (*systempb.ReportDeviceStorageResponse, error) {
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
	storage := req.GetStorage()
	if storage == nil || storage.GetObservedAt() != nil || len(storage.GetChannels()) > domainsystem.MaxStorageChannels {
		return nil, status.Error(codes.InvalidArgument, "invalid storage message")
	}
	in := portssystem.DeviceStorageReport{
		DvrID: req.GetDvrId(), CondominiumID: scope,
		Storage: domainsystem.DeviceStorage{
			State: storage.GetState(), DiskCount: storage.GetDiskCount(), FailedDisks: storage.GetFailedDisks(),
			ObservedAt: req.GetObservedAt().AsTime(),
		},
		Channels: make([]domainsystem.StorageChannel, 0, len(storage.GetChannels())),
	}
	for _, channel := range storage.GetChannels() {
		if channel == nil {
			return nil, status.Error(codes.InvalidArgument, "storage channel is required")
		}
		in.Channels = append(in.Channels, domainsystem.StorageChannel{
			Channel: channel.GetChannel(), Recording: channel.GetRecording(), Expected: channel.GetExpected(),
		})
	}
	resolved, err := h.ucReportStorage.Execute(ctx, in)
	switch {
	case errors.Is(err, usecasedevicehealth.ErrInvalidInput):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, portscommon.ErrNotFound):
		return nil, status.Error(codes.NotFound, "active DVR not found")
	case errors.Is(err, portscommon.ErrConflict):
		return nil, status.Error(codes.FailedPrecondition, "observation outside database time window")
	case err != nil:
		return nil, status.Error(codes.Internal, "failed to report device storage")
	}
	return &systempb.ReportDeviceStorageResponse{ResolvedCount: resolved}, nil
}
