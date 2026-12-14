package mysql

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestNew(t *testing.T) {
	_ = New(nil)
}

func TestRepositoryListExpiredScansCondominiumID(t *testing.T) {
	repo, mock, cleanup := newMockLiveStreamSessionRepository(t)
	defer cleanup()

	now := time.Date(2026, 4, 27, 20, 50, 0, 0, time.UTC)
	createdAt := now.Add(-time.Minute)
	updatedAt := now.Add(-30 * time.Second)

	mock.ExpectQuery(`(?s)SELECT\s+s\.id, s\.dvr_id, s\.camera_id, s\.user_id, s\.stream_id,\s+s\.requested_stream_type, s\.effective_stream_type, s\.stream_switch_reason, s\.stream_switched_at,\s+s\.expires_at, s\.created_at, s\.updated_at,\s+COALESCE\(d\.condominium_id, 0\) AS condominium_id\s+FROM live_stream_sessions s\s+JOIN dvrs d ON d\.id = s\.dvr_id\s+WHERE s\.expires_at <= \?\s+ORDER BY s\.updated_at ASC, s\.id ASC\s+LIMIT \?`).
		WithArgs(now, uint32(25)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"dvr_id",
			"camera_id",
			"user_id",
			"stream_id",
			"requested_stream_type",
			"effective_stream_type",
			"stream_switch_reason",
			"stream_switched_at",
			"expires_at",
			"created_at",
			"updated_at",
			"condominium_id",
		}).AddRow(
			uint64(7),
			uint64(2),
			uint64(3),
			uint64(4),
			"stream-7",
			nil,
			nil,
			nil,
			nil,
			now.Add(-time.Second),
			createdAt,
			updatedAt,
			uint64(1),
		))

	items, err := repo.ListExpired(context.Background(), now, 0, 25)
	if err != nil {
		t.Fatalf("ListExpired() err=%v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len(items)=%d want 1", len(items))
	}
	if items[0].CondominiumID != 1 {
		t.Fatalf("CondominiumID=%d want 1", items[0].CondominiumID)
	}
}

func TestRepositoryListExpiredScopesBeforeOrderingAndCapsLimit(t *testing.T) {
	repo, mock, cleanup := newMockLiveStreamSessionRepository(t)
	defer cleanup()
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)WHERE s\.expires_at <= \?\s+AND d\.condominium_id = \?\s+ORDER BY s\.updated_at ASC, s\.id ASC\s+LIMIT \?`).
		WithArgs(now, uint64(1), uint32(500)).
		WillReturnRows(liveSessionRow(7, 3, now.Add(-time.Minute)))
	mock.ExpectQuery(`(?s)WHERE s\.expires_at <= \?\s+ORDER BY s\.updated_at ASC, s\.id ASC\s+LIMIT \?`).
		WithArgs(now, uint32(100)).
		WillReturnRows(liveSessionRow(7, 3, now.Add(-time.Minute)))

	if _, err := repo.ListExpired(context.Background(), now, 1, 1_000_000); err != nil {
		t.Fatalf("scoped list: %v", err)
	}
	if _, err := repo.ListExpired(context.Background(), now, 0, 0); err != nil {
		t.Fatalf("default list: %v", err)
	}
}

func liveSessionRow(id, cameraID uint64, expiry time.Time) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "dvr_id", "camera_id", "user_id", "stream_id", "requested_stream_type", "effective_stream_type", "stream_switch_reason", "stream_switched_at", "expires_at", "created_at", "updated_at", "condominium_id"}).
		AddRow(id, uint64(2), cameraID, uint64(4), "stream", nil, nil, nil, nil, expiry, expiry.Add(-time.Hour), expiry.Add(-time.Minute), uint64(1))
}

func TestExpireUsesSecondPrecision(t *testing.T) {
	repo, mock, cleanup := newMockLiveStreamSessionRepository(t)
	defer cleanup()
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)SELECT.*FROM live_stream_sessions s.*WHERE s.id = \?`).WithArgs(uint64(7)).WillReturnRows(liveSessionRow(7, 3, now.Add(time.Minute)))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM cameras WHERE id = \? FOR UPDATE`).WithArgs(uint64(3)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(3)))
	mock.ExpectQuery(`(?s)SELECT.*FROM live_stream_sessions s.*WHERE s.id = \?.*FOR UPDATE OF s`).WithArgs(uint64(7)).WillReturnRows(liveSessionRow(7, 3, now.Add(time.Minute)))
	mock.ExpectExec(`UPDATE live_stream_sessions SET stopped_at = COALESCE\(stopped_at, UTC_TIMESTAMP\(\)\), expires_at = LEAST\(expires_at, UTC_TIMESTAMP\(\)\), updated_at = UTC_TIMESTAMP\(\) WHERE id = \?`).WithArgs(uint64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	out, err := repo.Expire(context.Background(), 7)
	if err != nil || !out.Deleted {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestDeleteExpiredPreservesRenewedSession(t *testing.T) {
	repo, mock, cleanup := newMockLiveStreamSessionRepository(t)
	defer cleanup()
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)SELECT.*FROM live_stream_sessions s.*WHERE s.id = \?`).WithArgs(uint64(7)).WillReturnRows(liveSessionRow(7, 3, now.Add(-time.Minute)))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM cameras WHERE id = \? FOR UPDATE`).WithArgs(uint64(3)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(3)))
	mock.ExpectQuery(`(?s)SELECT.*FROM live_stream_sessions s.*WHERE s.id = \?.*FOR UPDATE OF s`).WithArgs(uint64(7)).WillReturnRows(liveSessionRow(7, 3, now.Add(time.Minute)))
	mock.ExpectExec(`DELETE FROM live_stream_sessions WHERE id = \? AND expires_at <= UTC_TIMESTAMP\(6\)`).WithArgs(uint64(7)).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	out, err := repo.DeleteExpired(context.Background(), 7)
	if err != nil || out.Deleted {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestDeferExpiredPrunesOldRowsAndKeepsNewestMarker(t *testing.T) {
	repo, mock, cleanup := newMockLiveStreamSessionRepository(t)
	defer cleanup()
	now := time.Now().UTC()
	mock.ExpectQuery(`(?s)SELECT.*FROM live_stream_sessions s.*WHERE s.id = \?`).WithArgs(uint64(7)).WillReturnRows(liveSessionRow(7, 3, now.Add(-time.Minute)))
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id FROM cameras WHERE id = \? FOR UPDATE`).WithArgs(uint64(3)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uint64(3)))
	mock.ExpectQuery(`SELECT MAX\(id\) FROM live_stream_sessions WHERE camera_id = \? AND expires_at <= UTC_TIMESTAMP\(6\)`).WithArgs(uint64(3)).WillReturnRows(sqlmock.NewRows([]string{"max_id"}).AddRow(int64(9)))
	mock.ExpectExec(`DELETE FROM live_stream_sessions WHERE camera_id = \? AND expires_at <= UTC_TIMESTAMP\(6\) AND id <> \? LIMIT 100`).WithArgs(uint64(3), int64(9)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`UPDATE live_stream_sessions SET updated_at = UTC_TIMESTAMP\(\) WHERE id = \? AND expires_at <= UTC_TIMESTAMP\(6\)`).WithArgs(int64(9)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	deferred, pruned, err := repo.DeferExpired(context.Background(), 7)
	if err != nil || !deferred || pruned != 2 {
		t.Fatalf("deferred=%v pruned=%d err=%v", deferred, pruned, err)
	}
}

func newMockLiveStreamSessionRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}

	repo := New(&mysqldb.DB{DB: sqlDB})
	cleanup := func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sql expectations: %v", err)
		}
		_ = sqlDB.Close()
	}
	return repo, mock, cleanup
}
