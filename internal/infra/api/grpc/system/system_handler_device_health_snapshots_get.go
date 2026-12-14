package system

import (
	"context"
	"errors"

	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *SystemHandler) GetSystemDeviceHealthSnapshots(ctx context.Context, req *systempb.GetSystemDeviceHealthSnapshotsRequest) (*systempb.GetSystemDeviceHealthSnapshotsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	scope, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	refs := make([]domainsystem.DeviceHealthSnapshotRef, 0, len(req.GetRefs()))
	for _, ref := range req.GetRefs() {
		if ref == nil {
			continue
		}
		refs = append(refs, domainsystem.DeviceHealthSnapshotRef{
			ResourceType: ref.GetResourceType(),
			ResourceID:   ref.GetResourceId(),
		})
	}

	out, err := h.ucGetDeviceHealthSnapshots.Execute(ctx, usecasedevicehealth.GetSnapshotsInput{Refs: refs, CondominiumID: scope})
	if err != nil {
		if errors.Is(err, usecasedevicehealth.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	payload := make([]*systempb.SystemDeviceHealthSnapshot, 0, len(out))
	for _, item := range out {
		payload = append(payload, deviceHealthSnapshotToProto(item))
	}
	return &systempb.GetSystemDeviceHealthSnapshotsResponse{Items: payload}, nil
}
