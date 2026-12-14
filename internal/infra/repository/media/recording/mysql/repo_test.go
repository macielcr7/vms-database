package mysql

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestNew(t *testing.T) {
	_ = New(nil)
}

func TestRepository_Create_FailsWhenCreatedAtLookupFails(t *testing.T) {
	repo, mock, closeDB := newMockRecordingRepository(t)
	defer closeDB()

	start := time.Date(2026, time.March, 20, 10, 0, 0, 0, time.UTC)
	end := start.Add(5 * time.Minute)

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id FROM cameras .*FOR UPDATE").WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	mock.ExpectQuery("SELECT EXISTS.*FROM period_recordings").WillReturnRows(sqlmock.NewRows([]string{"blocked"}).AddRow(false))
	mock.ExpectExec(regexp.QuoteMeta(`
INSERT INTO recordings (
  dvr_id, camera_id, user_id, file_name, file_path, file_size, duration, start_time, end_time,
  recording_type, status, schedule_id, retention_days, root_recording_id, conversion_status
) VALUES (
  ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, 'pending', ?, ?, 0, 'pending'
)
`)).
		WithArgs(
			uint64(1),
			uint64(2),
			sql.NullInt64{Valid: false},
			"",
			"",
			sql.NullInt32{Int32: 300, Valid: true},
			start,
			end,
			"manual",
			sql.NullInt64{Valid: false},
			sql.NullInt64{Valid: false},
		).
		WillReturnResult(sqlmock.NewResult(42, 1))
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT created_at FROM recordings WHERE id = ?`)).
		WithArgs(uint64(42)).
		WillReturnError(sql.ErrConnDone)
	mock.ExpectRollback()

	_, err := repo.Create(context.Background(), portsmedia.RecordingCreateParams{
		DvrID:           1,
		CameraID:        2,
		RecordingType:   "manual",
		StartTime:       start,
		EndTime:         end,
		DurationSeconds: 300,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_Update_AppliesCASArgsInSQLOrder(t *testing.T) {
	repo, mock, closeDB := newMockRecordingRepository(t)
	defer closeDB()

	expectedStartedAt := time.Date(2026, time.March, 20, 11, 0, 0, 0, time.UTC)
	conversionStatus := "completed"
	expectedStatus := "converting"
	expectedGeneration := uint64(7)

	mock.ExpectExec(regexp.QuoteMeta("UPDATE recordings SET conversion_lease_expires_at = NULL, conversion_status = ? WHERE id = ? AND retention_attempt = 0 AND conversion_status = 'converting' AND COALESCE(conversion_lease_expires_at, TIMESTAMPADD(MINUTE, 15, COALESCE(updated_at, created_at))) > CURRENT_TIMESTAMP(6) AND conversion_status = ? AND conversion_started_at = ? AND conversion_generation = ?")).
		WithArgs(conversionStatus, uint64(42), expectedStatus, expectedStartedAt, expectedGeneration).
		WillReturnResult(sqlmock.NewResult(0, 1))

	updated, err := repo.Update(context.Background(), 42, portsmedia.RecordingUpdatePatch{
		ConversionStatus:             &conversionStatus,
		ExpectedConversionStatus:     &expectedStatus,
		ExpectedConversionStartedAt:  &expectedStartedAt,
		ExpectedConversionGeneration: &expectedGeneration,
	})
	if err != nil {
		t.Fatalf("Update() err=%v", err)
	}
	if !updated {
		t.Fatal("updated=false want true")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_Update_LeavesTerminalCaptureUnchangedAfterStart(t *testing.T) {
	repo, mock, closeDB := newMockRecordingRepository(t)
	defer closeDB()

	status, message := "processing", ""
	mock.ExpectExec(regexp.QuoteMeta("UPDATE recordings SET status = ?, status_message = NULL WHERE id = ? AND retention_attempt = 0 AND status IN ('pending', 'processing')")).
		WithArgs(status, uint64(42)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id FROM recordings WHERE id = ?")).
		WithArgs(uint64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(42)))

	updated, err := repo.Update(context.Background(), 42, portsmedia.RecordingUpdatePatch{Status: &status, StatusMessage: &message})
	if err != nil || !updated {
		t.Fatalf("Update() = %v, %v; want true, nil", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_UpdateLateFailureKeepsCompletedCapture(t *testing.T) {
	repo, mock, closeDB := newMockRecordingRepository(t)
	defer closeDB()

	status := "failed"
	mock.ExpectExec(regexp.QuoteMeta("UPDATE recordings SET status = ? WHERE id = ? AND retention_attempt = 0 AND status IN ('pending', 'processing', 'failed') AND continuation_generation = 0")).
		WithArgs(status, uint64(42)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT id FROM recordings WHERE id = ?")).
		WithArgs(uint64(42)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(42)))

	if updated, err := repo.Update(context.Background(), 42, portsmedia.RecordingUpdatePatch{Status: &status}); err != nil || !updated {
		t.Fatalf("Update() = %v, %v; want idempotent success", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRepository_ListPendingConversion_RequiresCompletedCapture(t *testing.T) {
	repo, mock, closeDB := newMockRecordingRepository(t)
	defer closeDB()

	mock.ExpectQuery(regexp.QuoteMeta("WHERE r.status = 'completed' AND r.conversion_status IN (?, ?) ORDER BY r.id ASC LIMIT ?")).
		WithArgs("pending", "queued", uint32(10)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	items, err := repo.ListPendingConversion(context.Background(), nil, 10)
	if err != nil || len(items) != 0 {
		t.Fatalf("ListPendingConversion() = %v, %v; want no items and no error", items, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func newMockRecordingRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}
	repo := New((&mysqldb.DB{DB: sqlDB}).WithRepository("media_recording"))

	return repo, mock, func() {
		_ = sqlDB.Close()
	}
}
