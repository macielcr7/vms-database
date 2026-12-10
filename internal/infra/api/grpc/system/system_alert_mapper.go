package system

import (
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func severityFromProto(value systempb.SystemAlertSeverity) domainsystem.AlertSeverity {
	switch value {
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_LOW:
		return domainsystem.AlertSeverityLow
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM:
		return domainsystem.AlertSeverityMedium
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH:
		return domainsystem.AlertSeverityHigh
	case systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL:
		return domainsystem.AlertSeverityCritical
	default:
		return ""
	}
}

func severityPtrFromProto(value *systempb.SystemAlertSeverity) *domainsystem.AlertSeverity {
	if value == nil {
		return nil
	}

	severity := severityFromProto(*value)
	return &severity
}

func severityToProto(value domainsystem.AlertSeverity) systempb.SystemAlertSeverity {
	switch value {
	case domainsystem.AlertSeverityLow:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_LOW
	case domainsystem.AlertSeverityMedium:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM
	case domainsystem.AlertSeverityHigh:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH
	case domainsystem.AlertSeverityCritical:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL
	default:
		return systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_UNSPECIFIED
	}
}

func alertToProto(alert domainsystem.Alert) *systempb.SystemAlert {
	out := &systempb.SystemAlert{
		Id:           alert.ID,
		AlertType:    alert.AlertType,
		Severity:     severityToProto(alert.Severity),
		Title:        alert.Title,
		Message:      alert.Message,
		Source:       alert.Source,
		Acknowledged: alert.Acknowledged,
		Resolved:     alert.Resolved,
		CreatedAt:    timestamppb.New(alert.CreatedAt),
		UpdatedAt:    timestamppb.New(alert.UpdatedAt),
	}
	if alert.ResourceType != nil {
		out.ResourceType = alert.ResourceType
	}
	if alert.ResourceID != nil {
		out.ResourceId = alert.ResourceID
	}
	if alert.AcknowledgedBy != nil {
		out.AcknowledgedBy = alert.AcknowledgedBy
	}
	if alert.AcknowledgedAt != nil {
		out.AcknowledgedAt = timestamppb.New(*alert.AcknowledgedAt)
	}
	if alert.ResolvedAt != nil {
		out.ResolvedAt = timestamppb.New(*alert.ResolvedAt)
	}
	return out
}
