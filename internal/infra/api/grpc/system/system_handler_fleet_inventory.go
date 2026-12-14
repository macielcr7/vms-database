package system

import (
	"context"
	"errors"

	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *SystemHandler) ListSystemFleetInventory(ctx context.Context, req *systempb.ListSystemFleetInventoryRequest) (*systempb.ListSystemFleetInventoryResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	scope, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	items, total, err := h.ucListFleetInventory.Execute(ctx, portssystem.FleetInventoryFilter{
		CondominiumID: scope, DeviceType: req.DeviceType, Status: req.Status, Query: req.Query,
		AttentionOnly: req.AttentionOnly, OfflineFirst: req.OfflineFirst, WithAlert: req.WithAlert,
		LastAlertSeverity: req.LastAlertSeverity, LastAlertState: req.LastAlertState,
		Limit: req.Limit, Offset: req.Offset, AfterID: req.AfterId, AfterStatus: req.AfterStatus, SkipTotal: req.SkipTotal,
	})
	if errors.Is(err, usecasedevicehealth.ErrInvalidInput) {
		return nil, status.Error(codes.InvalidArgument, "invalid fleet inventory filter")
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		return nil, status.Error(codes.Internal, "failed to list fleet inventory")
	}
	out := &systempb.ListSystemFleetInventoryResponse{Total: total, Items: make([]*systempb.SystemFleetInventoryItem, 0, len(items))}
	// A page of TEXT alerts may exceed the gRPC envelope. Reserve the
	// truncated flag and the tag and length prefix of each repeated item.
	used := proto.Size(out) + 2
	for _, item := range items {
		entry := &systempb.SystemFleetInventoryItem{Catalog: deviceHealthSnapshotToProto(item.Catalog), UpdatedAt: timestamppb.New(item.UpdatedAt)}
		if item.LastAlert != nil {
			entry.LastAlert = alertToProto(*item.LastAlert)
		}
		if item.LatestSnapshot != nil {
			entry.LatestSnapshot = deviceHealthSnapshotToProto(*item.LatestSnapshot)
		}
		used += proto.Size(entry) + 5
		if used > admission.MaxMessageBytes {
			if len(out.Items) == 0 {
				return nil, status.Error(codes.ResourceExhausted, "fleet inventory item too large")
			}
			out.Truncated = true
			break
		}
		out.Items = append(out.Items, entry)
	}
	return out, nil
}
