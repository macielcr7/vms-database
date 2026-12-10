package mysql

import (
	"database/sql"
	"testing"
	"time"
)

type notificationStateScanRow struct{}

func (notificationStateScanRow) Scan(dest ...any) error {
	lastNotifiedAt := time.Date(2026, 3, 14, 10, 5, 0, 0, time.UTC)
	createdAt := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 3, 14, 10, 6, 0, 0, time.UTC)
	remoteID := sql.NullString{String: " incident-1 ", Valid: true}
	remoteURL := sql.NullString{String: " https://example.com/inc/1 ", Valid: true}

	*(dest[0].(*uint64)) = 7
	*(dest[1].(*string)) = "pagerduty"
	*(dest[2].(*string)) = "critical"
	*(dest[3].(*time.Time)) = lastNotifiedAt
	*(dest[4].(*uint64)) = 3
	*(dest[5].(*sql.NullString)) = remoteID
	*(dest[6].(*sql.NullString)) = remoteURL
	*(dest[7].(*time.Time)) = createdAt
	*(dest[8].(*time.Time)) = updatedAt
	return nil
}

func TestScanNotificationState_MapsAndTrimsFields(t *testing.T) {
	got, err := scanNotificationState(notificationStateScanRow{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.AlertID != 7 || got.Channel != "pagerduty" || got.LastNotifiedSeverity != "critical" {
		t.Fatalf("got=%+v", got)
	}
	if got.RemoteResourceID == nil || *got.RemoteResourceID != "incident-1" {
		t.Fatalf("remoteResourceID=%v", got.RemoteResourceID)
	}
	if got.RemoteResourceURL == nil || *got.RemoteResourceURL != "https://example.com/inc/1" {
		t.Fatalf("remoteResourceURL=%v", got.RemoteResourceURL)
	}
	if got.NotificationCount != 3 {
		t.Fatalf("notificationCount=%d", got.NotificationCount)
	}
}
