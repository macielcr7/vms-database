//go:build integration

package mysql

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestListExpiredRecordingRetentionMySQL(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires direct access to the disposable MySQL fixture")
	}
	db, err := mysqldb.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	repo := New(db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if _, err := db.ExecContext(ctx, "SET SESSION time_zone = '+00:00'"); err != nil {
		t.Fatal(err)
	}
	fixture := fmt.Sprintf("retention-%d", time.Now().UnixNano())
	dvr, err := db.ExecContext(ctx, `INSERT INTO dvrs (name, ip_address, username, manufacturer)
VALUES (?, ?, 'fixture', 'fixture')`, fixture, fixture)
	if err != nil {
		t.Fatal(err)
	}
	dvrID, err := dvr.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanup, "DELETE FROM recordings WHERE dvr_id = ?", dvrID); err != nil {
			t.Error(err)
		}
		if _, err := db.ExecContext(cleanup, "DELETE FROM dvrs WHERE id = ?", dvrID); err != nil {
			t.Error(err)
		}
	})
	insert := func(createdAt time.Time, retentionDays any, conversionStatus string) uint64 {
		t.Helper()
		result, err := db.ExecContext(ctx, `INSERT INTO recordings (
  dvr_id, camera_id, file_name, file_path, start_time, end_time, status, conversion_status, created_at, retention_days
) VALUES (?, 0, 'fixture.mp4', '/fixture.mp4', ?, ?, 'completed', ?, ?, ?)`,
			dvrID, createdAt, createdAt, conversionStatus, createdAt, retentionDays)
		if err != nil {
			t.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return uint64(id)
	}
	// Simulate imported legacy rows without camera metadata.
	if _, err := db.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0"); err != nil {
		t.Fatal(err)
	}
	ref := time.Date(2000, time.January, 10, 12, 0, 0, 0, time.UTC)
	fallback := insert(ref.AddDate(0, 0, -30), nil, "failed")
	first := insert(ref.AddDate(0, 0, -3), 3, "completed")
	second := insert(ref.AddDate(0, 0, -3), 3, "completed")
	zero := insert(ref, 0, "skipped")
	insert(ref.Add(time.Second), 0, "completed")
	insert(ref.AddDate(0, 0, -1), 3, "completed")
	insert(ref.AddDate(0, 0, -10), 60, "completed")
	insert(ref.AddDate(0, 0, -60), 7, "pending")
	beforeFold := insert(time.Date(2026, time.November, 1, 5, 45, 0, 0, time.UTC), 1, "completed")
	afterFold := insert(time.Date(2026, time.November, 1, 6, 15, 0, 0, time.UTC), 1, "completed")
	if _, err := db.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 1"); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name      string
		zone      string
		reference time.Time
		want      []uint64
	}{
		{"UTC", "+00:00", ref, []uint64{fallback, first, second, zero}},
		{"fractional reference", "+00:00", ref.Add(-time.Microsecond), []uint64{}},
		{"fixed offset", "+05:30", ref, []uint64{}},
		{"daylight saving fold", "America/New_York", time.Date(2026, time.November, 2, 1, 30, 0, 0, time.UTC), []uint64{beforeFold, afterFold}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := db.ExecContext(ctx, "SET SESSION time_zone = ?", test.zone); err != nil {
				var mysqlErr *mysqldriver.MySQLError
				if test.zone == "America/New_York" && errors.As(err, &mysqlErr) && mysqlErr.Number == 1298 {
					t.Skip("requires MySQL named timezone data")
				}
				t.Fatal(err)
			}
			items, err := repo.ListExpired(ctx, test.reference, 30, nil, nil, 100)
			if err != nil {
				t.Fatal(err)
			}
			var found []uint64
			for _, item := range items {
				if item.DvrID == uint64(dvrID) && item.CameraID == 0 {
					found = append(found, item.ID)
				}
			}
			if test.name == "daylight saving fold" {
				found = slices.DeleteFunc(found, func(id uint64) bool { return id < beforeFold })
				slices.Sort(found)
			}
			if !slices.Equal(found, test.want) {
				t.Fatalf("expired recordings = %v, want %v", found, test.want)
			}
		})
	}
}
