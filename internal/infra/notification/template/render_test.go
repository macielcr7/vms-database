package template

import (
	"strings"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

func TestRenderSingle_UsesAlertTypeTemplate(t *testing.T) {
	rendered := RenderSingle(domainsystem.Alert{
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "DVR 12",
		Message:   "timeout",
		Source:    "vms-engine",
	})

	if !strings.Contains(rendered.Subject, "DVR offline") {
		t.Fatalf("subject=%q", rendered.Subject)
	}
	if !strings.Contains(rendered.Headline, "DVR indisponível") {
		t.Fatalf("headline=%q", rendered.Headline)
	}
}

func TestRenderDigest_GroupsAlerts(t *testing.T) {
	rendered := RenderDigest([]domainsystem.Alert{
		{AlertType: "DVR_OFFLINE", Severity: domainsystem.AlertSeverityHigh, Title: "A", Message: "m1"},
		{AlertType: "DVR_OFFLINE", Severity: domainsystem.AlertSeverityHigh, Title: "B", Message: "m2"},
		{AlertType: "CAMERA_OFFLINE", Severity: domainsystem.AlertSeverityCritical, Title: "C", Message: "m3"},
	})

	if !strings.Contains(rendered.Subject, "3 eventos") {
		t.Fatalf("subject=%q", rendered.Subject)
	}
	if !strings.Contains(rendered.Summary, "DVR_OFFLINE=2") || !strings.Contains(rendered.Summary, "CAMERA_OFFLINE=1") {
		t.Fatalf("summary=%q", rendered.Summary)
	}
	if len(rendered.Lines) != 3 {
		t.Fatalf("lines=%d want 3", len(rendered.Lines))
	}
}
