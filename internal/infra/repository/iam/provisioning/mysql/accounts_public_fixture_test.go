package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPublicAccountsInitOnEmptySchema(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery("FROM users WHERE id=1 OR").WithArgs(legacyDigest).
		WillReturnRows(sqlmock.NewRows([]string{"id", "role_id", "username", "email", "password_hash", "status", "scoped"}))
	mock.ExpectQuery("SELECT id FROM users ORDER BY id LIMIT 1 FOR UPDATE").WillReturnError(sql.ErrNoRows)
	mock.ExpectExec("INSERT INTO users").WithArgs("fixture-admin", "fixture@example.invalid", sqlmock.AnyArg(), "fixture-admin").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO user_activity_log").WithArgs("bootstrap.admin_provisioned", uint64(1)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery("SELECT\\s+COUNT").WithArgs(legacyDigest, legacyDigest).
		WillReturnRows(sqlmock.NewRows([]string{"administrators", "demo", "unprovisioned"}).AddRow(1, 0, 0))
	mock.ExpectCommit()
	err = Provision(context.Background(), db, &Admin{Username: "fixture-admin", Email: "fixture@example.invalid", Password: []byte(strings.Repeat("x", 16))}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPublicAccountsInitDoesNotTakeOverExistingAccount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery("FROM users WHERE id=1 OR").WithArgs(legacyDigest).
		WillReturnRows(sqlmock.NewRows([]string{"id", "role_id", "username", "email", "password_hash", "status", "scoped"}).
			AddRow(1, 1, "existing", "existing@example.invalid", "!", "active", false))
	mock.ExpectRollback()
	err = Provision(context.Background(), db, &Admin{Username: "fixture-admin", Email: "fixture@example.invalid", Password: []byte(strings.Repeat("x", 16))}, false)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
