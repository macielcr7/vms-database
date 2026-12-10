package system

import (
	"context"
	"errors"

	usecaseevent "github.com/macielcr7/vms-database/internal/application/usecase/system/event"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *SystemHandler) ListSystemEvents(ctx context.Context, req *systempb.ListSystemEventsRequest) (*systempb.ListSystemEventsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListEvents.Execute(ctx, usecaseevent.ListInput{
		State:        eventStatePtrFromProto(req.State),
		Resolved:     req.Resolved,
		Acknowledged: req.Acknowledged,
		Severity:     severityPtrFromProto(req.Severity),
		Source:       req.Source,
		EventType:    req.EventType,
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceId,
		Limit:        req.GetLimit(),
		Offset:       req.GetOffset(),
	})
	if err != nil {
		return nil, mapEventError(err)
	}

	resp := &systempb.ListSystemEventsResponse{Items: make([]*systempb.SystemEvent, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, eventToProto(item))
	}
	return resp, nil
}

func (h *SystemHandler) ListSystemEventAcknowledgements(ctx context.Context, req *systempb.ListSystemEventAcknowledgementsRequest) (*systempb.ListSystemEventAcknowledgementsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListEventAcks.Execute(ctx, usecaseevent.ListAcknowledgementsInput{
		EventID: req.GetEventId(),
	})
	if err != nil {
		return nil, mapEventError(err)
	}

	resp := &systempb.ListSystemEventAcknowledgementsResponse{
		Items: make([]*systempb.SystemEventAcknowledgement, 0, len(items)),
	}
	for _, item := range items {
		resp.Items = append(resp.Items, eventAcknowledgementToProto(item))
	}
	return resp, nil
}

func (h *SystemHandler) AcknowledgeSystemEvent(ctx context.Context, req *systempb.AcknowledgeSystemEventRequest) (*systempb.AcknowledgeSystemEventResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucAckEvent.Execute(ctx, usecaseevent.AcknowledgeInput{
		EventID:        req.GetEventId(),
		AcknowledgedBy: req.AcknowledgedBy,
	})
	if err != nil {
		return nil, mapEventError(err)
	}

	return &systempb.AcknowledgeSystemEventResponse{
		Event:   eventToProto(out.Event),
		Updated: out.Updated,
	}, nil
}

func (h *SystemHandler) ResolveSystemEvent(ctx context.Context, req *systempb.ResolveSystemEventRequest) (*systempb.ResolveSystemEventResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucResolveEvent.Execute(ctx, usecaseevent.ResolveInput{EventID: req.GetEventId()})
	if err != nil {
		return nil, mapEventError(err)
	}

	return &systempb.ResolveSystemEventResponse{
		Event:   eventToProto(out.Event),
		Updated: out.Updated,
	}, nil
}

func mapEventError(err error) error {
	switch {
	case errors.Is(err, usecaseevent.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return mapAlertError(err)
	}
}
