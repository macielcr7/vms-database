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

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT c.status=.*FOR UPDATE OF c FOR SHARE OF d").
		WithArgs(2, 1, 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"eligible"}).AddRow(true))
	mock.ExpectQuery("SELECT id FROM period_recordings WHERE camera_id=.*").
		WithArgs(2, 1, start, end, false).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery("SELECT EXISTS.*FROM period_recordings").WillReturnRows(sqlmock.NewRows([]string{"blocked"}).AddRow(false))
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO period_recordings
(dvr_id,camera_id,user_id,start_time,end_time,release_at,status,assisted_recovery)
VALUES (?,?,?,?,?,?,'pending',?)`)).
		WithArgs(1, 2, sql.NullInt64{Int64: 7, Valid: true}, start, end, releaseAt, nil).
		WillReturnResult(sqlmock.NewResult(24, 1))
	mock.ExpectCommit()
	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT` + periodRecordingColumns + `FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
` + periodRecordingReplayJoin + `WHERE p.id = ?
`)).
		WithArgs(uint64(24)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "dvr_id", "camera_id", "user_id", "start_time", "end_time", "release_at", "status",
			"status_message", "condominium_id", "replay_session_id", "created_at", "updated_at", "replay_id",
			"replay_dvr_id", "replay_camera_id", "replay_status", "conversion_status", "mp4_file_path",
			"mp4_file_size", "mp4_duration_seconds", "conversion_error", "original_deleted", "capture_generation",
			"period_run_unstarted_for_id", "has_open_media_alert",
		}).AddRow(
			uint64(24), uint64(1), uint64(2), sql.NullInt64{Int64: 7, Valid: true},
			start, end, releaseAt, "pending", sql.NullString{}, uint64(11), sql.NullInt64{},
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
			sql.NullInt64{}, sql.NullInt64{}, sql.NullInt64{}, "", "", "", int64(0), float64(0), "", false, uint64(0), uint64(0), false,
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
	if item.MediaState != "not_started" {
		t.Fatalf("media_state=%q want not_started", item.MediaState)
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

	mock.ExpectExec(regexp.QuoteMeta("UPDATE period_recordings SET status = ?, status_message = ?, replay_session_id = NULL WHERE id = ? AND auto_schedule_id IS NULL")).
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

	listFrom := `FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
`
	listWhere := `WHERE (? = 0 OR p.dvr_id = ?)
  AND (? = 0 OR p.camera_id = ?)
  AND (? = 0 OR p.user_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR p.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    p.status_message COLLATE utf8mb4_unicode_ci LIKE ?
    OR CAST(p.id AS CHAR) LIKE ?
    OR CAST(COALESCE(p.replay_session_id, 0) AS CHAR) LIKE ?
  ))
`
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) `+listFrom+listWhere)).
		WithArgs(uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(11), uint64(11), "pending", "pending", "", "%%", "%%", "%%").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT`+periodRecordingColumns+listFrom+periodRecordingReplayJoin+listWhere+` ORDER BY p.status ASC, p.id DESC
LIMIT ? OFFSET ?
`)).
		WithArgs(uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(11), uint64(11), "pending", "pending", "", "%%", "%%", "%%", 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "dvr_id", "camera_id", "user_id", "start_time", "end_time", "release_at", "status",
			"status_message", "condominium_id", "replay_session_id", "created_at", "updated_at", "replay_id",
			"replay_dvr_id", "replay_camera_id", "replay_status", "conversion_status", "mp4_file_path",
			"mp4_file_size", "mp4_duration_seconds", "conversion_error", "original_deleted", "capture_generation",
			"period_run_unstarted_for_id", "has_open_media_alert",
		}).AddRow(
			uint64(24), uint64(1), uint64(2), sql.NullInt64{Int64: 7, Valid: true},
			start, end, releaseAt, "pending", sql.NullString{}, uint64(11), sql.NullInt64{},
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
			time.Date(2026, time.March, 20, 12, 0, 0, 0, time.UTC),
			sql.NullInt64{}, sql.NullInt64{}, sql.NullInt64{}, "", "", "", int64(0), float64(0), "", false, uint64(0), uint64(0), false,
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
