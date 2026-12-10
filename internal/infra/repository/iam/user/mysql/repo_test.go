package mysql

import (
	"context"
	"database/sql"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestPairedFile_repo(t *testing.T) {}

func TestRepository_GetAuthByUsernameOrEmail_AllowsNullCondominiumID(t *testing.T) {
	repo, mock, closeDB := newMockUserRepository(t)
	defer closeDB()

	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT id, role_id, password_hash, status, force_password_change
     , condominium_id
FROM users
WHERE username = ? OR email = ?
LIMIT 1
`)).
		WithArgs("operator@example.com", "operator@example.com").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "role_id", "password_hash", "status", "force_password_change", "condominium_id",
		}).AddRow(
			uint64(7),
			uint64(3),
			"hash",
			sql.NullString{String: "active", Valid: true},
			sql.NullBool{Bool: false, Valid: true},
			nil,
		))

	item, err := repo.GetAuthByUsernameOrEmail(context.Background(), "operator@example.com")
	if err != nil {
		t.Fatalf("GetAuthByUsernameOrEmail() err=%v", err)
	}
	if item.CondominiumID != 0 {
		t.Fatalf("condominium_id=%d want 0", item.CondominiumID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func newMockUserRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}
	repo := New((&mysqldb.DB{DB: sqlDB}).WithRepository("iam_user"))

	return repo, mock, func() {
		_ = sqlDB.Close()
	}
}
