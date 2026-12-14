package mysql

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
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
SELECT s.id, s.user_id, u.role_id, COALESCE(u.condominium_id, 0) AS condominium_id, s.refresh_token_hash,
       s.is_active, s.expires_at, COALESCE(u.force_password_change, FALSE) AS force_password_change
FROM user_sessions s
JOIN users u ON u.id = s.user_id AND u.status = 'active'
WHERE s.id = ?
LIMIT 1
`)).
		WithArgs(uint64(99)).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "role_id", "condominium_id", "refresh_token_hash", "is_active", "expires_at", "force_password_change",
		}).AddRow(
			uint64(99),
			uint64(7),
			uint64(4),
			0,
			"refresh-hash",
			sql.NullBool{Bool: true, Valid: true},
			expiresAt,
			true,
		))

	item, err := repo.GetByID(context.Background(), 99)
	if err != nil {
		t.Fatalf("GetByID() err=%v", err)
	}
	if item.CondominiumID != 0 {
		t.Fatalf("condominium_id=%d want 0", item.CondominiumID)
	}
	if !item.ForcePasswordChange {
		t.Fatal("missing current password policy")
	}
	mock.ExpectQuery(regexp.QuoteMeta(selectSession + "WHERE s.refresh_token_hash = ? LIMIT 1")).
		WithArgs("refresh-hash").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "role_id", "condominium_id", "refresh_token_hash", "is_active", "expires_at", "force_password_change",
		}).AddRow(99, 7, 4, 0, "refresh-hash", true, expiresAt, true))
	refreshed, err := repo.GetByRefreshTokenHash(context.Background(), "refresh-hash")
	if err != nil || refreshed != item {
		t.Fatalf("refresh and access session policy differ, err=%v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_RotateRefreshTokenIfCurrent(t *testing.T) {
	repo, mock, closeDB := newMockSessionRepository(t)
	defer closeDB()

	expiresAt := time.Date(2026, time.April, 25, 13, 40, 0, 0, time.UTC)
	const sessionID = uint64(99)
	query := "^" + regexp.QuoteMeta(strings.TrimSpace(`
UPDATE user_sessions
SET refresh_token_hash = ?,
    expires_at = ?,
    last_activity = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND is_active = TRUE
  AND refresh_token_hash = ?
  AND expires_at > CURRENT_TIMESTAMP
`)) + "$"
	mock.ExpectExec(query).
		WithArgs("winning-hash", expiresAt, sessionID, "presented-hash").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(query).
		WithArgs("stale-hash", expiresAt, sessionID, "presented-hash").
		WillReturnResult(sqlmock.NewResult(0, 0))

	if updated, err := repo.RotateRefreshTokenIfCurrent(context.Background(), sessionID, "presented-hash", "winning-hash", expiresAt); err != nil || !updated {
		t.Fatalf("first rotation: updated=%v err=%v", updated, err)
	}
	if updated, err := repo.RotateRefreshTokenIfCurrent(context.Background(), sessionID, "presented-hash", "stale-hash", expiresAt); err != nil || updated {
		t.Fatalf("second rotation: updated=%v err=%v", updated, err)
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
