package system

import (
	"context"
	"errors"

	usecases "github.com/macielcr7/vms-database/internal/application/usecase/system/storage_incident"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func (h *SystemHandler) ListStorageIncidents(ctx context.Context, req *systempb.ListStorageIncidentsRequest) (*systempb.ListStorageIncidentsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	scope, err := storageIncidentScope(req.GetContext())
	if err != nil {
		return nil, err
	}
	items, hasMore, err := h.ucStorageIncidents.List(ctx, portssystem.StorageIncidentList{
		Scope: scope, IncidentID: req.GetIncidentId(), IncludeResolved: req.GetIncludeResolved(),
		Limit: req.GetLimit(), Offset: req.GetOffset(),
	})
	if err != nil {
		return nil, storageIncidentError(ctx, err)
	}
	out := &systempb.ListStorageIncidentsResponse{Items: make([]*systempb.StorageIncident, 0, len(items)), HasMore: hasMore}
	for _, item := range items {
		out.Items = append(out.Items, storageIncidentToProto(item))
	}
	if proto.Size(out) > admission.MaxMessageBytes {
		return nil, storageIncidentError(ctx, portssystem.ErrStorageIncidentDetailsLimit)
	}
	return out, nil
}

func (h *SystemHandler) UpdateStorageIncident(ctx context.Context, req *systempb.UpdateStorageIncidentRequest) (*systempb.UpdateStorageIncidentResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	scope, err := storageIncidentScope(req.GetContext())
	if err != nil {
		return nil, err
	}
	if ts := req.GetDueAt(); ts != nil && ts.CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid due_at")
	}
	if ts := req.GetMutedUntil(); ts != nil && ts.CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid muted_until")
	}
	item, err := h.ucStorageIncidents.Update(ctx, portssystem.StorageIncidentUpdate{
		Scope: scope, IncidentID: req.GetIncidentId(), Revision: req.GetRevision(), Action: domainsystem.StorageIncidentAction(req.GetAction()),
		Comment: req.GetComment(), DueAt: grpcshared.FromTimestamp(req.GetDueAt()), MutedUntil: grpcshared.FromTimestamp(req.GetMutedUntil()),
	})
	if err != nil {
		return nil, storageIncidentError(ctx, err)
	}
	out := &systempb.UpdateStorageIncidentResponse{Item: storageIncidentToProto(item)}
	if proto.Size(out) > admission.MaxMessageBytes {
		return nil, storageIncidentError(ctx, portssystem.ErrStorageIncidentDetailsLimit)
	}
	return out, nil
}

func storageIncidentScope(request *commonpb.RequestContext) (portssystem.StorageIncidentScope, error) {
	var scope portssystem.StorageIncidentScope
	if request.GetSourceService() != "vms-gateway" || request.GetUserId() == 0 {
		return scope, status.Error(codes.PermissionDenied, "authenticated Gateway user is required")
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(request, 0)
	if err != nil {
		return scope, status.Error(codes.PermissionDenied, "valid condominium scope is required")
	}
	return portssystem.StorageIncidentScope{ActorID: request.GetUserId(), CondominiumID: condominiumID}, nil
}

func storageIncidentError(ctx context.Context, err error) error {
	switch {
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	case errors.Is(err, usecases.ErrInvalidInput), errors.Is(err, domainsystem.ErrStorageIncidentTime):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, usecases.ErrUnavailable):
		return status.Error(codes.Unavailable, "storage incidents unavailable")
	case errors.Is(err, portscommon.ErrForbidden):
		return status.Error(codes.PermissionDenied, "invalid storage incident access scope")
	case errors.Is(err, portscommon.ErrNotFound):
		return status.Error(codes.NotFound, "storage incident not found")
	case errors.Is(err, portscommon.ErrConflict):
		return status.Error(codes.Aborted, "storage incident revision changed")
	case errors.Is(err, domainsystem.ErrStorageIncidentTransition):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, portssystem.ErrStorageIncidentDetailsLimit):
		return status.Error(codes.ResourceExhausted, "storage incident details exceed response limit")
	default:
		return status.Error(codes.Internal, "storage incident operation failed")
	}
}

func storageIncidentToProto(item domainsystem.StorageIncident) *systempb.StorageIncident {
	out := &systempb.StorageIncident{
		Id: item.ID, DvrId: item.DVRID, CondominiumId: item.CondominiumID, DvrName: item.DVRName, CondominiumName: item.CondominiumName,
		OpenedAt: grpcshared.ToTimestamp(item.OpenedAt), RecoveredAt: grpcshared.ToTimestamp(item.RecoveredAt), ClosedAt: grpcshared.ToTimestamp(item.ClosedAt),
		OwnerId: item.OwnerID, OwnerName: item.OwnerName, DueAt: grpcshared.ToTimestamp(item.DueAt), MutedUntil: grpcshared.ToTimestamp(item.MutedUntil), Revision: item.Revision,
		Members: make([]*systempb.StorageIncidentMember, 0, len(item.Members)), Events: make([]*systempb.StorageIncidentEvent, 0, len(item.Events)),
	}
	for _, member := range item.Members {
		out.Members = append(out.Members, &systempb.StorageIncidentMember{
			AlertId: member.AlertID, CameraId: member.CameraID, Channel: member.Channel, CameraName: member.CameraName,
			StartedAt: grpcshared.ToTimestamp(member.StartedAt), EndedAt: grpcshared.ToTimestamp(member.EndedAt),
		})
	}
	for _, event := range item.Events {
		out.Events = append(out.Events, &systempb.StorageIncidentEvent{
			Id: event.ID, ActorId: event.ActorID, Action: event.Action, Comment: event.Comment, CreatedAt: grpcshared.ToTimestamp(event.CreatedAt), Notification: event.Notification,
		})
	}
	return out
}
