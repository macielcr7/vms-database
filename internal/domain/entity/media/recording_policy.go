package media

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type RecordingPolicy struct {
	ID            uint64
	Name          string
	Description   string
	Enabled       bool
	Status        string
	RetentionDays uint32
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	CreatedBy     uint64
	UpdatedBy     uint64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type RecordingPolicyParams struct {
	ID            uint64
	Name          string
	Description   string
	Enabled       bool
	Status        string
	RetentionDays uint32
	StartTime     string
	EndTime       string
	DaysOfWeek    []uint32
	CreatedBy     uint64
	UpdatedBy     uint64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func NewRecordingPolicyParams(in RecordingPolicyParams) (RecordingPolicyParams, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.StartTime = normalizeRecordingPolicyClock(in.StartTime)
	in.EndTime = normalizeRecordingPolicyClock(in.EndTime)
	in.Status = strings.ToLower(strings.TrimSpace(in.Status))
	in.DaysOfWeek = normalizeRecordingPolicyDays(in.DaysOfWeek)

	if in.Name == "" {
		return RecordingPolicyParams{}, fmt.Errorf("name is required")
	}
	if len(in.Name) > 100 {
		return RecordingPolicyParams{}, fmt.Errorf("name is invalid")
	}
	if len(in.Description) > 255 {
		return RecordingPolicyParams{}, fmt.Errorf("description is invalid")
	}
	if in.RetentionDays > 3650 {
		return RecordingPolicyParams{}, fmt.Errorf("retention_days is invalid")
	}
	if _, err := time.Parse("15:04:05", in.StartTime); err != nil {
		return RecordingPolicyParams{}, fmt.Errorf("start_time is invalid")
	}
	if _, err := time.Parse("15:04:05", in.EndTime); err != nil {
		return RecordingPolicyParams{}, fmt.Errorf("end_time is invalid")
	}
	if len(in.DaysOfWeek) == 0 {
		return RecordingPolicyParams{}, fmt.Errorf("days_of_week is required")
	}

	switch in.Status {
	case "", "active":
		in.Status = "active"
	case "inactive":
	default:
		return RecordingPolicyParams{}, fmt.Errorf("status is invalid")
	}

	return in, nil
}

func normalizeRecordingPolicyClock(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) == len("15:04") {
		return trimmed + ":00"
	}
	return trimmed
}

func normalizeRecordingPolicyDays(days []uint32) []uint32 {
	out := make([]uint32, 0, len(days))
	for _, day := range days {
		if day < 1 || day > 7 {
			continue
		}
		if slices.Contains(out, day) {
			continue
		}
		out = append(out, day)
	}
	return out
}
