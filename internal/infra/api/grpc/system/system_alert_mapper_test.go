package system

import (
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
)

func TestSeverityFromProto(t *testing.T) {
	t.Parallel()

	cases := map[systempb.SystemAlertSeverity]domainsystem.AlertSeverity{
		systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_LOW:         domainsystem.AlertSeverityLow,
		systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM:      domainsystem.AlertSeverityMedium,
		systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH:        domainsystem.AlertSeverityHigh,
		systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL:    domainsystem.AlertSeverityCritical,
		systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_UNSPECIFIED: "",
	}

	for in, want := range cases {
		if got := severityFromProto(in); got != want {
			t.Fatalf("severityFromProto(%v)=%q want=%q", in, got, want)
		}
	}
}

func TestSeverityToProto(t *testing.T) {
	t.Parallel()

	cases := map[domainsystem.AlertSeverity]systempb.SystemAlertSeverity{
		domainsystem.AlertSeverityLow:       systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_LOW,
		domainsystem.AlertSeverityMedium:    systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM,
		domainsystem.AlertSeverityHigh:      systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH,
		domainsystem.AlertSeverityCritical:  systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL,
		domainsystem.AlertSeverity("other"): systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_UNSPECIFIED,
	}

	for in, want := range cases {
		if got := severityToProto(in); got != want {
			t.Fatalf("severityToProto(%q)=%v want=%v", in, got, want)
		}
	}
}

func TestAlertToProto_MapsOptionalFields(t *testing.T) {
	t.Parallel()

	resourceType := "camera"
	resourceID := uint64(9)
	ackBy := uint64(3)
	ackAt := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	resolvedAt := time.Date(2026, 3, 14, 12, 5, 0, 0, time.UTC)
	createdAt := time.Date(2026, 3, 14, 11, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 3, 14, 11, 5, 0, 0, time.UTC)

	got := alertToProto(domainsystem.Alert{
		ID:             7,
		AlertType:      "CAMERA_OFFLINE",
		Severity:       domainsystem.AlertSeverityHigh,
		Title:          "Câmera offline",
		Message:        "Sem sinal",
		Source:         "vms-gateway",
		ResourceType:   &resourceType,
		ResourceID:     &resourceID,
		Acknowledged:   true,
		AcknowledgedBy: &ackBy,
		AcknowledgedAt: &ackAt,
		Resolved:       true,
		ResolvedAt:     &resolvedAt,
		CreatedAt:      createdAt,
		UpdatedAt:      updatedAt,
	})

	if got.GetId() != 7 || got.GetSeverity() != systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH {
		t.Fatalf("proto=%+v", got)
	}
	if got.GetResourceType() != resourceType || got.GetResourceId() != resourceID || got.GetAcknowledgedBy() != ackBy {
		t.Fatalf("proto=%+v", got)
	}
	if got.GetAcknowledgedAt().AsTime() != ackAt || got.GetResolvedAt().AsTime() != resolvedAt {
		t.Fatalf("proto=%+v", got)
	}
}
