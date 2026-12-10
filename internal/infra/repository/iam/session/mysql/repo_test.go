package mysql

import (
	"context"
	"database/sql"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestNew(t *testing.T) {
	_ = New(nil)
}

func TestRepository_GetByID_AllowsNullCondominiumID(t *testing.T) {
	repo, mock, closeDB := newMockSessionRepository(t)
	defer closeDB()

	expiresAt := time.Date(2026, time.April, 25, 13, 40, 0, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT s.id, s.user_id, u.role_id, COALESCE(u.condominium_id, 0) AS condominium_id, s.refresh_token_hash, s.is_active, s.expires_at
FROM user_sessions s
JOIN users u ON u.id = s.user_id
WHERE s.id = ?
LIMIT 1
`)).
		WithArgs(uint64(99)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "role_id", "condominium_id", "refresh_token_hash", "is_active", "expires_at",
		}).AddRow(
			uint64(99),
			uint64(7),
			uint64(4),
			0,
			"refresh-hash",
			sql.NullBool{Bool: true, Valid: true},
			expiresAt,
		))

	item, err := repo.GetByID(context.Background(), 99)
	if err != nil {
		t.Fatalf("GetByID() err=%v", err)
	}
	if item.CondominiumID != 0 {
		t.Fatalf("condominium_id=%d want 0", item.CondominiumID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func newMockSessionRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}
	repo := New((&mysqldb.DB{DB: sqlDB}).WithRepository("iam_session"))

	return repo, mock, func() {
		_ = sqlDB.Close()
	}
}
