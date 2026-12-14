package mysql

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestPasswordUpdateRechecksSessionAfterHashing(t *testing.T) {
	repo, mock, closeDB := newMockUserRepository(t)
	defer closeDB()
	ctx := context.Background()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT password_hash FROM users WHERE id = ?"+activePasswordSession)).
		WithArgs(7, 42).WillReturnRows(sqlmock.NewRows([]string{"password_hash"}).AddRow("oldhash"))
	if hash, err := repo.GetPasswordHashForSession(ctx, 7, 42); err != nil || hash != "oldhash" {
		t.Fatalf("missing hash, err=%v", err)
	}
	hash := "newhash"
	unset := false
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE users SET password_hash = ?, password_changed_at = CURRENT_TIMESTAMP, force_password_change = ?, auth_generation = auth_generation + 1 WHERE id = ?"+activePasswordSession)).
		WithArgs(hash, false, 7, 42).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	_, err := repo.Update(ctx, 7, portsiam.UserUpdatePatch{PasswordHash: &hash, PasswordSessionID: 42, ForcePasswordChange: &unset})
	if !errors.Is(err, portsiam.ErrSessionAuthorizationChanged) {
		t.Fatalf("revoked session should abort the update, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestForcePasswordChangeRollsBackIfSessionRevocationFails(t *testing.T) {
	repo, mock, closeDB := newMockUserRepository(t)
	defer closeDB()
	forced := true
	failure := errors.New("revoke failed")
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("UPDATE users SET force_password_change = ?, auth_generation = auth_generation + 1 WHERE id = ?")).
		WithArgs(true, 7).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE user_sessions SET is_active = FALSE").WithArgs(7).WillReturnError(failure)
	mock.ExpectRollback()
	_, err := repo.Update(context.Background(), 7, portsiam.UserUpdatePatch{ForcePasswordChange: &forced, InvalidateSessions: true})
	if !errors.Is(err, failure) {
		t.Fatalf("revocation failure should abort the update, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRepository_GetAuthByUsernameOrEmail_AllowsNullCondominiumID(t *testing.T) {
	repo, mock, closeDB := newMockUserRepository(t)
	defer closeDB()

	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT id, role_id, password_hash, status, force_password_change
     , condominium_id, auth_generation
FROM users
WHERE username = ? OR email = ?
LIMIT 1
`)).
		WithArgs("operator@example.com", "operator@example.com").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "role_id", "password_hash", "status", "force_password_change", "condominium_id", "auth_generation",
		}).AddRow(
			uint64(7),
			uint64(3),
			"hash",
			sql.NullString{String: "active", Valid: true},
			sql.NullBool{Bool: false, Valid: true},
			nil,
			uint64(9),
		))

	item, err := repo.GetAuthByUsernameOrEmail(context.Background(), "operator@example.com")
	if err != nil {
		t.Fatalf("GetAuthByUsernameOrEmail() err=%v", err)
	}
	if item.CondominiumID != 0 {
		t.Fatalf("condominium_id=%d want 0", item.CondominiumID)
	}
	if item.AuthGeneration != 9 {
		t.Fatalf("auth_generation=%d, want 9", item.AuthGeneration)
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
