package system

import (
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

func webhookEndpointToProto(in domainsystem.WebhookEndpoint) *systempb.SystemWebhookEndpoint {
	out := &systempb.SystemWebhookEndpoint{
		Id:                  in.ID,
		Name:                in.Name,
		Url:                 in.URL,
		Status:              webhookEndpointStatusToProto(in.Status),
		MinSeverity:         severityToProto(in.MinSeverity),
		TimeoutSeconds:      in.TimeoutSeconds,
		HasBearerToken:      in.HasBearerToken,
		HasSecret:           in.HasSecret,
		SuccessCount_24H:    in.SuccessCount24h,
		FailedCount_24H:     in.FailedCount24h,
		RetryMaxAttempts:    in.RetryMaxAttempts,
		RetryBackoffSeconds: in.RetryBackoffSeconds,
		CreatedAt:           grpcshared.ToTimestamp(in.CreatedAt),
		UpdatedAt:           grpcshared.ToTimestamp(in.UpdatedAt),
	}
	if in.Description != nil {
		out.Description = in.Description
	}
	if in.LastDeliveryStatus != nil {
		value := webhookDeliveryStatusToProto(*in.LastDeliveryStatus)
		out.LastDeliveryStatus = &value
	}
	if in.LastDeliveryAttemptedAt != nil {
		out.LastDeliveryAttemptedAt = grpcshared.ToTimestamp(*in.LastDeliveryAttemptedAt)
	}
	if in.LastErrorMessage != nil {
		out.LastErrorMessage = in.LastErrorMessage
	}
	return out
}

func webhookDeliveryToProto(in domainsystem.WebhookDelivery) *systempb.SystemWebhookDelivery {
	out := &systempb.SystemWebhookDelivery{
		Id:                  in.ID,
		EndpointName:        in.EndpointName,
		EndpointUrl:         in.EndpointURL,
		EndpointScope:       webhookDeliveryScopeToProto(in.EndpointScope),
		AlertId:             in.AlertID,
		WebhookEvent:        in.WebhookEvent,
		Status:              webhookDeliveryStatusToProto(in.Status),
		DurationMs:          in.DurationMs,
		AttemptNumber:       in.AttemptNumber,
		MaxAttempts:         in.MaxAttempts,
		RetryBackoffSeconds: in.RetryBackoffSeconds,
		AttemptedAt:         grpcshared.ToTimestamp(in.AttemptedAt),
		CreatedAt:           grpcshared.ToTimestamp(in.CreatedAt),
	}
	if in.EndpointID != nil {
		out.EndpointId = in.EndpointID
	}
	if in.HTTPStatus != nil {
		out.HttpStatus = in.HTTPStatus
	}
	if in.ErrorMessage != nil {
		out.ErrorMessage = in.ErrorMessage
	}
	if in.RetryOfDeliveryID != nil {
		out.RetryOfDeliveryId = in.RetryOfDeliveryID
	}
	if in.NextAttemptAt != nil {
		out.NextAttemptAt = grpcshared.ToTimestamp(*in.NextAttemptAt)
	}
	return out
}

func webhookEndpointStatusToProto(value domainsystem.WebhookEndpointStatus) systempb.SystemWebhookEndpointStatus {
	switch value {
	case domainsystem.WebhookEndpointStatusActive:
		return systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_ACTIVE
	case domainsystem.WebhookEndpointStatusInactive:
		return systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_INACTIVE
	default:
		return systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_UNSPECIFIED
	}
}

func webhookEndpointStatusPtrFromProto(value *systempb.SystemWebhookEndpointStatus) *domainsystem.WebhookEndpointStatus {
	if value == nil {
		return nil
	}
	out := webhookEndpointStatusFromProto(*value)
	return &out
}

func webhookEndpointStatusFromProto(value systempb.SystemWebhookEndpointStatus) domainsystem.WebhookEndpointStatus {
	switch value {
	case systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_ACTIVE:
		return domainsystem.WebhookEndpointStatusActive
	case systempb.SystemWebhookEndpointStatus_SYSTEM_WEBHOOK_ENDPOINT_STATUS_INACTIVE:
		return domainsystem.WebhookEndpointStatusInactive
	default:
		return ""
	}
}

func webhookDeliveryScopeToProto(value domainsystem.WebhookDeliveryScope) systempb.SystemWebhookDeliveryScope {
	switch value {
	case domainsystem.WebhookDeliveryScopeManaged:
		return systempb.SystemWebhookDeliveryScope_SYSTEM_WEBHOOK_DELIVERY_SCOPE_MANAGED
	case domainsystem.WebhookDeliveryScopeEnvironment:
		return systempb.SystemWebhookDeliveryScope_SYSTEM_WEBHOOK_DELIVERY_SCOPE_ENVIRONMENT
	default:
		return systempb.SystemWebhookDeliveryScope_SYSTEM_WEBHOOK_DELIVERY_SCOPE_UNSPECIFIED
	}
}

func webhookDeliveryStatusToProto(value domainsystem.WebhookDeliveryStatus) systempb.SystemWebhookDeliveryStatus {
	switch value {
	case domainsystem.WebhookDeliveryStatusSuccess:
		return systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_SUCCESS
	case domainsystem.WebhookDeliveryStatusFailed:
		return systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_FAILED
	default:
		return systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_UNSPECIFIED
	}
}

func webhookDeliveryStatusPtrFromProto(value *systempb.SystemWebhookDeliveryStatus) *domainsystem.WebhookDeliveryStatus {
	if value == nil {
		return nil
	}
	out := webhookDeliveryStatusFromProto(*value)
	return &out
}

func webhookDeliveryStatusFromProto(value systempb.SystemWebhookDeliveryStatus) domainsystem.WebhookDeliveryStatus {
	switch value {
	case systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_SUCCESS:
		return domainsystem.WebhookDeliveryStatusSuccess
	case systempb.SystemWebhookDeliveryStatus_SYSTEM_WEBHOOK_DELIVERY_STATUS_FAILED:
		return domainsystem.WebhookDeliveryStatusFailed
	default:
		return ""
	}
}
