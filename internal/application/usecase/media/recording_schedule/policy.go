package recording_schedule

import (
	"fmt"
	"time"
)

func calculateNextRun(now time.Time, startTime string, daysOfWeek []uint32) (time.Time, error) {
	startTOD, err := parseClock(startTime)
	if err != nil {
		return time.Time{}, err
	}
	now = now.UTC()
	allowed := normalizeDays(daysOfWeek)

	for offset := 0; offset <= 8; offset++ {
		day := now.AddDate(0, 0, offset)
		if _, ok := allowed[isoWeekday(day.Weekday())]; !ok {
			continue
		}
		candidate := dateAt(day, startTOD)
		if !candidate.Before(now) {
			return candidate, nil
		}
	}

	return time.Time{}, fmt.Errorf("next occurrence not found")
}

func parseClock(value string) (time.Duration, error) {
	t, err := time.Parse("15:04:05", value)
	if err != nil {
		return 0, fmt.Errorf("parse clock %q: %w", value, err)
	}
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second, nil
}

func dateAt(day time.Time, clock time.Duration) time.Time {
	base := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	return base.Add(clock)
}

func normalizeDays(days []uint32) map[uint32]struct{} {
	out := make(map[uint32]struct{}, len(days))
	for _, day := range days {
		if day >= 1 && day <= 7 {
			out[day] = struct{}{}
		}
	}
	return out
}

func isoWeekday(day time.Weekday) uint32 {
	if day == time.Sunday {
		return 7
	}
	return uint32(day)
}
