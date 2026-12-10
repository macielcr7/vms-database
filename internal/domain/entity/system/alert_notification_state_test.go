package system

import (
	"testing"
	"time"
)

func TestNewAlertNotificationStateUpsertParams_Normalizes(t *testing.T) {
	now := time.Date(2026, 3, 14, 10, 0, 0, 0, time.FixedZone("x", -3*3600))
	got, err := NewAlertNotificationStateUpsertParams(AlertNotificationStateUpsertParams{
		AlertID:    7,
		Channel:    " slack ",
		Severity:   AlertSeverityHigh,
		NotifiedAt: now,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Channel != "slack" {
		t.Fatalf("channel=%q", got.Channel)
	}
	if !got.NotifiedAt.Equal(now.UTC()) {
		t.Fatalf("notifiedAt=%v want %v", got.NotifiedAt, now.UTC())
	}
}

func TestNewAlertNotificationStateUpsertParams_Validates(t *testing.T) {
	_, err := NewAlertNotificationStateUpsertParams(AlertNotificationStateUpsertParams{})
	if err == nil {
		t.Fatalf("expected validation error")
	}
}

func TestNewAlertNotificationStateRemoteResourceParams_Normalizes(t *testing.T) {
	got, err := NewAlertNotificationStateRemoteResourceParams(AlertNotificationStateRemoteResourceParams{
		AlertID:           7,
		Channel:           " pagerduty ",
		RemoteResourceID:  " incident-1 ",
		RemoteResourceURL: " https://example.com/inc/1 ",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.Channel != "pagerduty" || got.RemoteResourceID != "incident-1" || got.RemoteResourceURL != "https://example.com/inc/1" {
		t.Fatalf("got=%+v", got)
	}
}
