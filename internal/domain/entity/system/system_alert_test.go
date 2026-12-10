package system

import "testing"

func TestNewAlertUpsertParams_ValidatesResourcePair(t *testing.T) {
	resourceType := "camera"
	_, err := NewAlertUpsertParams(AlertUpsertParams{
		AlertType:    "CAMERA_OFFLINE",
		Severity:     AlertSeverityHigh,
		Title:        "Camera offline",
		Message:      "camera 10 offline",
		Source:       "vms-engine",
		ResourceType: &resourceType,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestNewAlertUpsertParams_NormalizesFields(t *testing.T) {
	resourceType := " camera "
	resourceID := uint64(10)
	got, err := NewAlertUpsertParams(AlertUpsertParams{
		AlertType:    " CAMERA_OFFLINE ",
		Severity:     AlertSeverityHigh,
		Title:        " Camera offline ",
		Message:      " down ",
		Source:       " vms-engine ",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if got.AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%q want CAMERA_OFFLINE", got.AlertType)
	}
	if got.Source != "vms-engine" {
		t.Fatalf("source=%q want vms-engine", got.Source)
	}
	if got.ResourceType == nil || *got.ResourceType != "camera" {
		t.Fatalf("resource_type=%v want camera", got.ResourceType)
	}
}

func TestAlertSeverityLessThan(t *testing.T) {
	if !AlertSeverityLow.LessThan(AlertSeverityHigh) {
		t.Fatalf("expected low < high")
	}
	if AlertSeverityCritical.LessThan(AlertSeverityMedium) {
		t.Fatalf("expected critical >= medium")
	}
}
