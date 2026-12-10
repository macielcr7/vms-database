package mysql

import (
	"database/sql"
	"testing"
	"time"
)

type scheduleScannerStub struct {
	values []any
}

func (s scheduleScannerStub) Scan(dest ...any) error {
	for index := range dest {
		switch target := dest[index].(type) {
		case *uint64:
			*target = s.values[index].(uint64)
		case *string:
			*target = s.values[index].(string)
		case *bool:
			*target = s.values[index].(bool)
		case *sql.NullInt64:
			*target = s.values[index].(sql.NullInt64)
		case *sql.NullString:
			*target = s.values[index].(sql.NullString)
		case *sql.NullTime:
			*target = s.values[index].(sql.NullTime)
		default:
			panic("unsupported scan target")
		}
	}
	return nil
}

func TestNew_AllowsNilDB(t *testing.T) {
	repo := New(nil)
	if repo == nil || repo.db != nil {
		t.Fatalf("repo=%+v", repo)
	}
}

func TestSanitizeLimit_DefaultsToOneHundred(t *testing.T) {
	if got := sanitizeLimit(0); got != 100 {
		t.Fatalf("sanitizeLimit(0)=%d", got)
	}
	if got := sanitizeLimit(7); got != 7 {
		t.Fatalf("sanitizeLimit(7)=%d", got)
	}
}

func TestScanSchedule_MapsNullableFields(t *testing.T) {
	now := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	item, err := scanSchedule(scheduleScannerStub{values: []any{
		uint64(9),
		uint64(1),
		uint64(10),
		sql.NullInt64{Int64: 77, Valid: true},
		"Diária",
		sql.NullInt64{Int64: 33, Valid: true},
		sql.NullInt64{Int64: 45, Valid: true},
		true,
		"08:00",
		"09:00",
		sql.NullString{String: `[1,2,3]`, Valid: true},
		"active",
		sql.NullTime{Time: now, Valid: true},
		sql.NullTime{Time: now.Add(time.Hour), Valid: true},
		sql.NullTime{Time: now, Valid: true},
		sql.NullTime{Time: now, Valid: true},
	}})
	if err != nil {
		t.Fatalf("scanSchedule error: %v", err)
	}
	if item.ID != 9 || item.UserID != 77 || len(item.DaysOfWeek) != 3 {
		t.Fatalf("item=%+v", item)
	}
	if item.ProfileID != 33 {
		t.Fatalf("item=%+v", item)
	}
	if item.RetentionDays != 45 {
		t.Fatalf("item=%+v", item)
	}
	if !item.LastRunTime.Equal(now) || !item.NextRunTime.Equal(now.Add(time.Hour)) {
		t.Fatalf("item=%+v", item)
	}
}
