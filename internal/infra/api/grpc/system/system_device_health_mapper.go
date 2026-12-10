package system

import (
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func deviceHealthStatePtr(value *string) *domainsystem.DeviceHealthEventState {
	if value == nil {
		return nil
	}
	state := domainsystem.DeviceHealthEventState(strings.ToLower(strings.TrimSpace(*value)))
	return &state
}

func deviceHealthEventTypePtr(value *string) *domainsystem.DeviceHealthEventType {
	if value == nil {
		return nil
	}
	eventType := domainsystem.DeviceHealthEventType(strings.ToLower(strings.TrimSpace(*value)))
	return &eventType
}

func deviceHealthEventToProto(item domainsystem.DeviceHealthEvent) *systempb.SystemDeviceHealthEvent {
	out := &systempb.SystemDeviceHealthEvent{
		Id:                item.ID,
		AlertId:           item.AlertID,
		AlertType:         item.AlertType,
		EventType:         string(item.EventType),
		State:             string(item.State),
		Severity:          severityToProto(item.Severity),
		Title:             item.Title,
		Message:           item.Message,
		Source:            item.Source,
		ResourceType:      item.ResourceType,
		ResourceId:        item.ResourceID,
		AlertAcknowledged: item.AlertAcknowledged,
		AlertResolved:     item.AlertResolved,
		OccurredAt:        timestamppb.New(item.OccurredAt),
	}
	if item.AcknowledgedBy != nil {
		value := *item.AcknowledgedBy
		out.AcknowledgedBy = &value
	}
	return out
}
