package system

import (
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func eventStateFromProto(value systempb.SystemEventState) domainsystem.EventState {
	switch value {
	case systempb.SystemEventState_SYSTEM_EVENT_STATE_NEW:
		return domainsystem.EventStateNew
	case systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED:
		return domainsystem.EventStateAcknowledged
	case systempb.SystemEventState_SYSTEM_EVENT_STATE_RESOLVED:
		return domainsystem.EventStateResolved
	default:
		return ""
	}
}

func eventStatePtrFromProto(value *systempb.SystemEventState) *domainsystem.EventState {
	if value == nil {
		return nil
	}
	state := eventStateFromProto(*value)
	return &state
}

func eventStateToProto(value domainsystem.EventState) systempb.SystemEventState {
	switch value {
	case domainsystem.EventStateNew:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_NEW
	case domainsystem.EventStateAcknowledged:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_ACKNOWLEDGED
	case domainsystem.EventStateResolved:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_RESOLVED
	default:
		return systempb.SystemEventState_SYSTEM_EVENT_STATE_UNSPECIFIED
	}
}

func eventToProto(item domainsystem.Event) *systempb.SystemEvent {
	out := &systempb.SystemEvent{
		Id:        item.ID,
		AlertId:   item.AlertID,
		EventType: item.EventType,
		Severity:  severityToProto(item.Severity),
		Title:     item.Title,
		Message:   item.Message,
		Source:    item.Source,
		State:     eventStateToProto(item.State),
		CreatedAt: timestamppb.New(item.CreatedAt),
		UpdatedAt: timestamppb.New(item.UpdatedAt),
	}
	if item.ResourceType != nil {
		out.ResourceType = item.ResourceType
	}
	if item.ResourceID != nil {
		out.ResourceId = item.ResourceID
	}
	if item.AcknowledgedBy != nil {
		out.AcknowledgedBy = item.AcknowledgedBy
	}
	if item.AcknowledgedAt != nil {
		out.AcknowledgedAt = timestamppb.New(*item.AcknowledgedAt)
	}
	if item.ResolvedAt != nil {
		out.ResolvedAt = timestamppb.New(*item.ResolvedAt)
	}
	return out
}

func eventAcknowledgementToProto(item domainsystem.EventAcknowledgement) *systempb.SystemEventAcknowledgement {
	out := &systempb.SystemEventAcknowledgement{
		Id:             item.ID,
		EventId:        item.EventID,
		AlertId:        item.AlertID,
		AcknowledgedAt: timestamppb.New(item.AcknowledgedAt),
		CreatedAt:      timestamppb.New(item.CreatedAt),
	}
	if item.AcknowledgedBy != nil {
		out.AcknowledgedBy = item.AcknowledgedBy
	}
	if item.AcknowledgedUsername != nil {
		out.AcknowledgedUsername = item.AcknowledgedUsername
	}
	if item.AcknowledgedFullName != nil {
		out.AcknowledgedFullName = item.AcknowledgedFullName
	}
	return out
}
