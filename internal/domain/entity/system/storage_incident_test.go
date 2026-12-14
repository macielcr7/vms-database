package system

import (
	"errors"
	"testing"
	"time"
)

func TestStorageIncidentApply(t *testing.T) {
	now := time.Date(2026, 4, 1, 13, 0, 0, 0, time.UTC)
	t.Run("closing requires recovered storage and reopening preserves recovery", func(t *testing.T) {
		var incident StorageIncident
		if err := incident.Apply(StorageIncidentClose, 7, now, time.Time{}, time.Time{}); !errors.Is(err, ErrStorageIncidentTransition) {
			t.Fatalf("close before recovery: %v", err)
		}
		incident.RecoveredAt = now.Add(-time.Minute)
		if err := incident.Apply(StorageIncidentClose, 7, now, time.Time{}, time.Time{}); err != nil || !incident.ClosedAt.Equal(now) {
			t.Fatalf("close after recovery: %v, %v", incident.ClosedAt, err)
		}
		if err := incident.Apply(StorageIncidentReopen, 7, now, time.Time{}, time.Time{}); err != nil || !incident.ClosedAt.IsZero() || incident.RecoveredAt.IsZero() {
			t.Fatalf("reopen got closed=%v recovered=%v err=%v", incident.ClosedAt, incident.RecoveredAt, err)
		}
	})
	t.Run("muting is limited to the next seven days", func(t *testing.T) {
		var incident StorageIncident
		limit := now.Add(7 * 24 * time.Hour)
		if err := incident.Apply(StorageIncidentMute, 7, now, time.Time{}, limit.Add(time.Microsecond)); !errors.Is(err, ErrStorageIncidentTime) {
			t.Fatalf("mute beyond seven days: %v", err)
		}
		if err := incident.Apply(StorageIncidentMute, 7, now, time.Time{}, limit); err != nil || !incident.MutedUntil.Equal(limit) {
			t.Fatalf("mute at the seven-day limit: %v, %v", incident.MutedUntil, err)
		}
		if err := incident.Apply(StorageIncidentUnmute, 7, now, time.Time{}, time.Time{}); err != nil || !incident.MutedUntil.IsZero() {
			t.Fatalf("unmute: %v, %v", incident.MutedUntil, err)
		}
	})
}
