package media

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type RecordingSchedule struct {
	Runs          []RecordingScheduleRun
	RunsTruncated bool
	ID            uint64
	DvrID         uint64
	CameraID      uint64
	UserID        uint64
	ScheduleName  string
	ProfileID     uint64
	RetentionDays uint32
	Enabled       bool
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	Status        string
	LastRunTime   time.Time
	NextRunTime   time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type RecordingScheduleRun struct {
	ScheduledStart time.Time
	RecordingID    uint64
	Outcome        string
	OutcomeReason  string
}

type RecordingScheduleParams struct {
	DvrID         uint64
	CameraID      uint64
	UserID        uint64
	ScheduleName  string
	ProfileID     uint64
	RetentionDays uint32
	Enabled       bool
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	Status        string
	LastRunTime   time.Time
	NextRunTime   time.Time
}

func NewRecordingScheduleParams(in RecordingScheduleParams) (RecordingScheduleParams, error) {
	in.ScheduleName = strings.TrimSpace(in.ScheduleName)
	in.StartTime = normalizeRecordingScheduleClock(in.StartTime)
	in.EndTime = normalizeRecordingScheduleClock(in.EndTime)
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))

	if in.DvrID == 0 {
		return RecordingScheduleParams{}, fmt.Errorf("dvr_id is required")
	}
	if in.CameraID == 0 {
		return RecordingScheduleParams{}, fmt.Errorf("camera_id is required")
	}
	if in.ScheduleName == "" {
		return RecordingScheduleParams{}, fmt.Errorf("schedule_name is required")
	}
	if len(in.ScheduleName) > 100 {
		return RecordingScheduleParams{}, fmt.Errorf("schedule_name is invalid")
	}
	if in.RetentionDays > 3650 {
		return RecordingScheduleParams{}, fmt.Errorf("retention_days is invalid")
	}
	if _, err := time.Parse("15:04:05", in.StartTime); err != nil {
		return RecordingScheduleParams{}, fmt.Errorf("start_time is invalid")
	}
	if _, err := time.Parse("15:04:05", in.EndTime); err != nil {
		return RecordingScheduleParams{}, fmt.Errorf("end_time is invalid")
	}
	in.DaysOfWeek = normalizeRecordingScheduleDays(in.DaysOfWeek)
	if len(in.DaysOfWeek) == 0 {
		return RecordingScheduleParams{}, fmt.Errorf("days_of_week is required")
	}
	switch in.Status {
	case "", "active":
		in.Status = "active"
	case "inactive":
	default:
		return RecordingScheduleParams{}, fmt.Errorf("status is invalid")
	}
	if !in.Enabled || in.Status != "active" {
		in.NextRunTime = time.Time{}
	}
	return in, nil
}

func normalizeRecordingScheduleClock(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) == len("15:04") {
		return trimmed + ":00"
	}
	return trimmed
}

func normalizeRecordingScheduleDays(days []uint32) []uint32 {
	seen := make(map[uint32]struct{}, len(days))
	out := make([]uint32, 0, len(days))
	for _, day := range days {
		if day < 1 || day > 7 {
			continue
		}
		if _, ok := seen[day]; ok {
			continue
		}
		seen[day] = struct{}{}
		out = append(out, day)
	}
	slices.Sort(out)
	return out
}
