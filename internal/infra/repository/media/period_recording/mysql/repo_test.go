package mysql

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestNew(t *testing.T) {
	_ = New(nil)
}

func TestRepository_Create_InsertsPendingStatus(t *testing.T) {
	repo, mock, closeDB := newMockPeriodRecordingRepository(t)
	defer closeDB()

	start := time.Date(2026, time.March, 20, 11, 58, 0, 0, time.UTC)
	end := time.Date(2026, time.March, 20, 12, 4, 0, 0, time.UTC)
	releaseAt := time.Date(2026, time.March, 20, 12, 4, 59, 0, time.UTC)

	mock.ExpectExec(regexp.QuoteMeta(`
INSERT INTO period_recordings (
  dvr_id, camera_id, user_id, start_time, end_time, release_at, status
) VALUES (
  ?, ?, ?, ?, ?, ?, 'pending'
)
`)).
		WithArgs(
			uint64(1),
			uint64(2),
			sql.NullInt64{Int64: 7, Valid: true},
			start,
			end,
			releaseAt,
		).
		WillReturnResult(sqlmock.NewResult(24, 1))
	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT
  p.id, p.dvr_id, p.camera_id, p.user_id, p.start_time, p.end_time, p.release_at, p.status, p.status_message,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  p.replay_session_id, p.created_at, p.updated_at
FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
WHERE p.id = ?
`)).
		WithArgs(uint64(24)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "dvr_id", "camera_id", "user_id", "start_time", "end_time", "release_at", "status",
			"status_message", "condominium_id", "replay_session_id", "created_at", "updated_at",
		}).AddRow(
			uint64(24), uint64(1), uint64(2), sql.NullInt64{Int64: 7, Valid: true},
			start, end, releaseAt, "pending", sql.NullString{}, uint64(11), sql.NullInt64{},
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
		))

	item, err := repo.Create(context.Background(), portsmedia.PeriodRecordingCreateParams{
		DvrID:     1,
		CameraID:  2,
		UserID:    7,
		StartTime: start,
		EndTime:   end,
		ReleaseAt: releaseAt,
	})
	if err != nil {
		t.Fatalf("Create() err=%v", err)
	}
	if item.Status != "pending" {
		t.Fatalf("status=%q want pending", item.Status)
	}
	if item.CondominiumID != 11 {
		t.Fatalf("condominium_id=%d want 11", item.CondominiumID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_UpdateStatus_ClearsReplaySessionIDWhenZero(t *testing.T) {
	repo, mock, closeDB := newMockPeriodRecordingRepository(t)
	defer closeDB()

	status := "processing"
	message := "released"
	replaySessionID := uint64(0)

	mock.ExpectExec(regexp.QuoteMeta("UPDATE period_recordings SET status = ?, status_message = ?, replay_session_id = NULL WHERE id = ?")).
		WithArgs(status, message, uint64(24)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	updated, err := repo.UpdateStatus(context.Background(), 24, portsmedia.PeriodRecordingUpdateStatusPatch{
		Status:          &status,
		StatusMessage:   &message,
		ReplaySessionID: &replaySessionID,
	})
	if err != nil {
		t.Fatalf("UpdateStatus() err=%v", err)
	}
	if !updated {
		t.Fatal("updated=false want true")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_List_QualifiesStatusFilterWithTableAlias(t *testing.T) {
	repo, mock, closeDB := newMockPeriodRecordingRepository(t)
	defer closeDB()

	start := time.Date(2026, time.March, 20, 11, 58, 0, 0, time.UTC)
	end := time.Date(2026, time.March, 20, 12, 4, 0, 0, time.UTC)
	releaseAt := time.Date(2026, time.March, 20, 12, 4, 59, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT COUNT(*)
FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
WHERE (? = 0 OR dvr_id = ?)
  AND (? = 0 OR camera_id = ?)
  AND (? = 0 OR user_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR p.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    p.status_message COLLATE utf8mb4_unicode_ci LIKE ?
    OR CAST(p.id AS CHAR) LIKE ?
    OR CAST(COALESCE(p.replay_session_id, 0) AS CHAR) LIKE ?
  ))
`)).
		WithArgs(uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(11), uint64(11), "pending", "pending", "", "%%", "%%", "%%").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT
  p.id, p.dvr_id, p.camera_id, p.user_id, p.start_time, p.end_time, p.release_at, p.status, p.status_message,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  p.replay_session_id, p.created_at, p.updated_at
FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
WHERE (? = 0 OR dvr_id = ?)
  AND (? = 0 OR camera_id = ?)
  AND (? = 0 OR user_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR p.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    p.status_message COLLATE utf8mb4_unicode_ci LIKE ?
    OR CAST(p.id AS CHAR) LIKE ?
    OR CAST(COALESCE(p.replay_session_id, 0) AS CHAR) LIKE ?
  ))
ORDER BY p.status ASC, p.id DESC
LIMIT ? OFFSET ?
`)).
		WithArgs(uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(11), uint64(11), "pending", "pending", "", "%%", "%%", "%%", 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "dvr_id", "camera_id", "user_id", "start_time", "end_time", "release_at", "status",
			"status_message", "condominium_id", "replay_session_id", "created_at", "updated_at",
		}).AddRow(
			uint64(24), uint64(1), uint64(2), sql.NullInt64{Int64: 7, Valid: true},
			start, end, releaseAt, "pending", sql.NullString{}, uint64(11), sql.NullInt64{},
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
		))

	items, total, err := repo.List(
		context.Background(),
		portsmedia.PeriodRecordingListFilter{
			CondominiumID: 11,
			Status:        "pending",
		},
		portscommon.Pagination{
			Page:    1,
			PerPage: 20,
			Sort:    "status",
			Order:   "asc",
		},
	)
	if err != nil {
		t.Fatalf("List() err=%v", err)
	}
	if total != 1 {
		t.Fatalf("total=%d want 1", total)
	}
	if len(items) != 1 {
		t.Fatalf("len(items)=%d want 1", len(items))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func newMockPeriodRecordingRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}
	repo := New((&mysqldb.DB{DB: sqlDB}).WithRepository("media_period_recording"))

	return repo, mock, func() {
		_ = sqlDB.Close()
	}
}
