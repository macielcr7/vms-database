package system

import (
	"context"
	"errors"

	usecaseexternalevent "github.com/macielcr7/vms-database/internal/application/usecase/system/external_event"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *SystemHandler) RecordSystemExternalEvent(ctx context.Context, req *systempb.RecordSystemExternalEventRequest) (*systempb.RecordSystemExternalEventResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	reqContext := req.GetContext()

	item, err := h.ucRecordExternal.Execute(ctx, usecaseexternalevent.RecordInput{
		AlertID:        req.GetAlertId(),
		EventType:      req.GetEventType(),
		Severity:       severityFromProto(req.GetSeverity()),
		Title:          req.GetTitle(),
		Message:        req.GetMessage(),
		Source:         req.GetSource(),
		ResourceType:   req.ResourceType,
		ResourceID:     req.ResourceId,
		Deduplicated:   req.GetDeduplicated(),
		CorrelationID:  requestContextCorrelationID(reqContext),
		RequestID:      requestContextRequestID(reqContext),
		IdempotencyKey: requestContextIdempotencyKey(reqContext),
		SourceService:  requestContextSourceService(reqContext),
		RawPayloadJSON: req.GetRawPayloadJson(),
	})
	if err != nil {
		if errors.Is(err, usecaseexternalevent.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &systempb.RecordSystemExternalEventResponse{Event: externalEventToProto(item)}, nil
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	out := value
	return &out
}

func requestContextCorrelationID(ctx *commonpb.RequestContext) *string {
	if ctx == nil {
		return nil
	}
	return optionalString(ctx.GetCorrelationId())
}

func requestContextRequestID(ctx *commonpb.RequestContext) *string {
	if ctx == nil {
		return nil
	}
	return optionalString(ctx.GetRequestId())
}

func requestContextIdempotencyKey(ctx *commonpb.RequestContext) *string {
	if ctx == nil {
		return nil
	}
	return optionalString(ctx.GetIdempotencyKey())
}

func requestContextSourceService(ctx *commonpb.RequestContext) *string {
	if ctx == nil {
		return nil
	}
	return optionalString(ctx.GetSourceService())
}
