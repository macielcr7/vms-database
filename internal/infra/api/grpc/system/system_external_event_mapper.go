package system

import (
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

func externalEventToProto(item domainsystem.ExternalEvent) *systempb.SystemExternalEvent {
	out := &systempb.SystemExternalEvent{
		Id:             item.ID,
		AlertId:        item.AlertID,
		EventType:      item.EventType,
		Severity:       severityToProto(item.Severity),
		Title:          item.Title,
		Message:        item.Message,
		Source:         item.Source,
		Deduplicated:   item.Deduplicated,
		RawPayloadJson: item.RawPayloadJSON,
		CreatedAt:      grpcshared.ToTimestamp(item.CreatedAt),
	}
	if item.ResourceType != nil {
		out.ResourceType = item.ResourceType
	}
	if item.ResourceID != nil {
		out.ResourceId = item.ResourceID
	}
	if item.CorrelationID != nil {
		out.CorrelationId = item.CorrelationID
	}
	if item.RequestID != nil {
		out.RequestId = item.RequestID
	}
	if item.IdempotencyKey != nil {
		out.IdempotencyKey = item.IdempotencyKey
	}
	if item.SourceService != nil {
		out.SourceService = item.SourceService
	}
	return out
}
