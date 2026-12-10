package media

import (
	"testing"
	"time"
)

func TestRecordingSchedule_CarriesExpectedFields(t *testing.T) {
	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	item := RecordingSchedule{
		ID:           9,
		DvrID:        1,
		CameraID:     10,
		UserID:       77,
		ScheduleName: "Diária",
		Enabled:      true,
		StartTime:    "08:00",
		EndTime:      "09:00",
		DaysOfWeek:   []uint32{1, 2, 3},
		Status:       "active",
		LastRunTime:  now,
		NextRunTime:  now.Add(time.Hour),
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if item.ID != 9 || item.DvrID != 1 || item.CameraID != 10 || item.UserID != 77 {
		t.Fatalf("item=%+v", item)
	}
	if item.ScheduleName != "Diária" || !item.Enabled || item.Status != "active" {
		t.Fatalf("item=%+v", item)
	}
}
