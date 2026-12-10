package system

import (
	"context"
	"errors"

	usecasewebhook "github.com/macielcr7/vms-database/internal/application/usecase/system/webhook"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *SystemHandler) ListSystemWebhookEndpoints(ctx context.Context, req *systempb.ListSystemWebhookEndpointsRequest) (*systempb.ListSystemWebhookEndpointsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListWebhooks.Execute(ctx, usecasewebhook.ListEndpointsInput{
		Status: webhookEndpointStatusPtrFromProto(req.Status),
	})
	if err != nil {
		return nil, mapWebhookError(err)
	}

	resp := &systempb.ListSystemWebhookEndpointsResponse{Items: make([]*systempb.SystemWebhookEndpoint, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, webhookEndpointToProto(item))
	}
	return resp, nil
}

func (h *SystemHandler) CreateSystemWebhookEndpoint(ctx context.Context, req *systempb.CreateSystemWebhookEndpointRequest) (*systempb.CreateSystemWebhookEndpointResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucCreateWebhook.Execute(ctx, domainsystem.WebhookEndpointParams{
		Name:                req.GetName(),
		Description:         req.Description,
		URL:                 req.GetUrl(),
		Status:              webhookEndpointStatusFromProto(req.GetStatus()),
		MinSeverity:         severityFromProto(req.GetMinSeverity()),
		TimeoutSeconds:      req.GetTimeoutSeconds(),
		RetryMaxAttempts:    req.GetRetryMaxAttempts(),
		RetryBackoffSeconds: req.GetRetryBackoffSeconds(),
		BearerToken:         req.BearerToken,
		Secret:              req.Secret,
	})
	if err != nil {
		return nil, mapWebhookError(err)
	}
	return &systempb.CreateSystemWebhookEndpointResponse{Endpoint: webhookEndpointToProto(item)}, nil
}

func (h *SystemHandler) UpdateSystemWebhookEndpoint(ctx context.Context, req *systempb.UpdateSystemWebhookEndpointRequest) (*systempb.UpdateSystemWebhookEndpointResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucUpdateWebhook.Execute(ctx, usecasewebhook.UpdateEndpointInput{
		EndpointID: req.GetEndpointId(),
		Params: domainsystem.WebhookEndpointParams{
			Name:                req.GetName(),
			Description:         req.Description,
			URL:                 req.GetUrl(),
			Status:              webhookEndpointStatusFromProto(req.GetStatus()),
			MinSeverity:         severityFromProto(req.GetMinSeverity()),
			TimeoutSeconds:      req.GetTimeoutSeconds(),
			RetryMaxAttempts:    req.GetRetryMaxAttempts(),
			RetryBackoffSeconds: req.GetRetryBackoffSeconds(),
			BearerToken:         req.BearerToken,
			Secret:              req.Secret,
		},
		ClearBearerToken: req.GetClearBearerToken(),
		ClearSecret:      req.GetClearSecret(),
	})
	if err != nil {
		return nil, mapWebhookError(err)
	}
	return &systempb.UpdateSystemWebhookEndpointResponse{Endpoint: webhookEndpointToProto(item)}, nil
}

func (h *SystemHandler) DeleteSystemWebhookEndpoint(ctx context.Context, req *systempb.DeleteSystemWebhookEndpointRequest) (*systempb.DeleteSystemWebhookEndpointResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	deleted, err := h.ucDeleteWebhook.Execute(ctx, req.GetEndpointId())
	if err != nil {
		return nil, mapWebhookError(err)
	}
	return &systempb.DeleteSystemWebhookEndpointResponse{Deleted: deleted}, nil
}

func (h *SystemHandler) ListSystemWebhookDeliveries(ctx context.Context, req *systempb.ListSystemWebhookDeliveriesRequest) (*systempb.ListSystemWebhookDeliveriesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListDeliveries.Execute(ctx, usecasewebhook.ListDeliveriesInput{
		EndpointID:   req.EndpointId,
		Status:       webhookDeliveryStatusPtrFromProto(req.Status),
		WebhookEvent: req.WebhookEvent,
		Limit:        req.GetLimit(),
		Offset:       req.GetOffset(),
	})
	if err != nil {
		return nil, mapWebhookError(err)
	}

	resp := &systempb.ListSystemWebhookDeliveriesResponse{Items: make([]*systempb.SystemWebhookDelivery, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, webhookDeliveryToProto(item))
	}
	return resp, nil
}

func (h *SystemHandler) TestSystemWebhookEndpoint(ctx context.Context, req *systempb.TestSystemWebhookEndpointRequest) (*systempb.TestSystemWebhookEndpointResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucTestWebhook.Execute(ctx, usecasewebhook.TestEndpointInput{
		EndpointID: req.GetEndpointId(),
		Mode:       usecasewebhook.TestEndpointMode(req.GetMode()),
		Severity:   severityFromProto(req.GetSeverity()),
		Title:      req.GetTitle(),
		Message:    req.GetMessage(),
		Source:     req.GetSource(),
	})
	if err != nil {
		return nil, mapWebhookError(err)
	}
	return &systempb.TestSystemWebhookEndpointResponse{Delivery: webhookDeliveryToProto(item)}, nil
}

func (h *SystemHandler) RetrySystemWebhookDelivery(ctx context.Context, req *systempb.RetrySystemWebhookDeliveryRequest) (*systempb.RetrySystemWebhookDeliveryResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucRetryWebhook.Execute(ctx, req.GetDeliveryId())
	if err != nil {
		return nil, mapWebhookError(err)
	}
	return &systempb.RetrySystemWebhookDeliveryResponse{Delivery: webhookDeliveryToProto(item)}, nil
}

func mapWebhookError(err error) error {
	switch {
	case errors.Is(err, portscommon.ErrNotFound):
		return status.Error(codes.NotFound, "webhook resource not found")
	case errors.Is(err, portscommon.ErrConflict):
		return status.Error(codes.AlreadyExists, "webhook endpoint already exists")
	case errors.Is(err, usecasewebhook.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
