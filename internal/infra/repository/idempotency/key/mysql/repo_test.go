package mysql

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestNew(t *testing.T) {
	_ = New(nil)
}

func TestRepository_Acquire_ReacquiresExpiredKeyWithNewOwnerToken(t *testing.T) {
	repo, mock, closeDB := newMockRepository(t)
	defer closeDB()

	createdAt := time.Date(2026, time.March, 1, 10, 0, 0, 0, time.UTC)
	expiredAt := createdAt.Add(-time.Minute)

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(`
INSERT INTO idempotency_keys (scope, idempotency_key, request_hash, owner_token, status, expires_at)
VALUES (?, ?, ?, ?, 'started', ?)
ON DUPLICATE KEY UPDATE id = id + LAST_INSERT_ID(0)
`)).
		WithArgs("scope-1", "key-1", sqlmock.AnyArg(), "owner-new", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(`
SELECT scope, idempotency_key, request_hash, owner_token, status, response_json, expires_at, created_at, execution_started_at
FROM idempotency_keys
WHERE scope = ? AND idempotency_key = ?
FOR UPDATE
`)).
		WithArgs("scope-1", "key-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"scope", "idempotency_key", "request_hash", "owner_token", "status", "response_json", "expires_at", "created_at", "execution_started_at",
		}).AddRow("scope-1", "key-1", "hash-old", "owner-old", "started", nil, expiredAt, createdAt, nil))
	mock.ExpectExec(regexp.QuoteMeta(`
UPDATE idempotency_keys
SET request_hash = ?, owner_token = ?, status = 'started', response_json = NULL, expires_at = ?, created_at = CURRENT_TIMESTAMP
WHERE scope = ? AND idempotency_key = ?
`)).
		WithArgs(sqlmock.AnyArg(), "owner-new", sqlmock.AnyArg(), "scope-1", "key-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	out, err := repo.Acquire(context.Background(), "scope-1", "key-1", "hash-new", "owner-new", 60)
	if err != nil {
		t.Fatalf("Acquire() err=%v", err)
	}
	if out.Result != "acquired" {
		t.Fatalf("result=%q want acquired", out.Result)
	}
	if out.Record.RequestHash != "hash-new" {
		t.Fatalf("request_hash=%q want hash-new", out.Record.RequestHash)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_Complete_UsesOwnerTokenFence(t *testing.T) {
	repo, mock, closeDB := newMockRepository(t)
	defer closeDB()

	mock.ExpectExec(regexp.QuoteMeta(`
UPDATE idempotency_keys
SET status='completed', response_json = ?, execution_started_at = IF(?, execution_started_at, NULL)
WHERE scope = ? AND idempotency_key = ?
  AND status = 'started'
  AND (owner_token = ? OR owner_token IS NULL)
`)).
		WithArgs(sqlmock.AnyArg(), false, "scope-1", "key-1", "owner-a").
		WillReturnResult(sqlmock.NewResult(0, 1))

	updated, err := repo.Complete(context.Background(), "scope-1", "key-1", "owner-a", map[string]any{"ok": true}, false)
	if err != nil {
		t.Fatalf("Complete() err=%v", err)
	}
	if !updated {
		t.Fatal("updated=false want true")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func TestRepository_Fail_UsesOwnerTokenFence(t *testing.T) {
	repo, mock, closeDB := newMockRepository(t)
	defer closeDB()

	mock.ExpectExec(regexp.QuoteMeta(`
UPDATE idempotency_keys
SET status='failed', response_json = ?
WHERE scope = ? AND idempotency_key = ?
  AND status = 'started' AND execution_started_at IS NULL
  AND (owner_token = ? OR owner_token IS NULL)
`)).
		WithArgs(sqlmock.AnyArg(), "scope-1", "key-1", "owner-a").
		WillReturnResult(sqlmock.NewResult(0, 1))

	updated, err := repo.Fail(context.Background(), "scope-1", "key-1", "owner-a", "boom")
	if err != nil {
		t.Fatalf("Fail() err=%v", err)
	}
	if !updated {
		t.Fatal("updated=false want true")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sql expectations: %v", err)
	}
}

func newMockRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}
	repo := New((&mysqldb.DB{DB: sqlDB}).WithRepository("idempotency_key"))

	return repo, mock, func() {
		_ = sqlDB.Close()
	}
}
