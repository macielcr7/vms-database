//go:build integration

package mysql

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	driver "github.com/go-sql-driver/mysql"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestControlDataPruneMySQL(t *testing.T) {
	dsn := os.Getenv("VMS_CONTROL_DATA_TEST_DSN")
	if dsn == "" {
		t.Skip("requires the disposable vms_control_data_test schema")
	}
	cfg, err := driver.ParseDSN(dsn)
	if err != nil || cfg.DBName != "vms_control_data_test" {
		t.Fatal("requires the disposable vms_control_data_test schema")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := mysqldb.OpenContext(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(t *testing.T, statement string, args ...any) int64 {
		t.Helper()
		result, err := db.ExecContext(ctx, statement, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	count := func(t *testing.T, want int, statement string, args ...any) {
		t.Helper()
		var got int
		if err := db.QueryRowContext(ctx, statement, args...).Scan(&got); err != nil || got != want {
			t.Fatalf("count=%d, want %d, err=%v", got, want, err)
		}
	}
	before := time.Date(2002, 1, 1, 0, 0, 0, 0, time.UTC)
	old := before.Add(-time.Hour)
	recent := before.Add(time.Hour)
	future := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	repo := New(db)
	prune := func(t *testing.T, class string, limit int, apply bool, matched, deleted int64, budgetExceeded bool) {
		t.Helper()
		out, err := repo.Prune(ctx, class, before, limit, apply)
		if err != nil || out.Matched != matched || out.Deleted != deleted || out.BudgetExceeded != budgetExceeded {
			t.Fatalf("%s %+v, err=%v; matched=%d deleted=%d budget=%v", class, out, err, matched, deleted, budgetExceeded)
		}
	}

	t.Run("sessions", func(t *testing.T) {
		role := exec(t, "INSERT INTO roles (name) VALUES ('control-data-role')")
		user := exec(t, `INSERT INTO users (username, email, password_hash, full_name, role_id)
VALUES ('control-data-user', 'control-data@example.test', 'fixture', 'Control data', ?)`, role)
		exec(t, `INSERT INTO user_sessions (user_id, refresh_token_hash, expires_at)
VALUES (?, ?, ?), (?, ?, ?)`, user, fmt.Sprintf("%064d", user), old, user, fmt.Sprintf("%064d", user+1), future)
		prune(t, "sessions", 1, false, 1, 0, false)
		count(t, 2, "SELECT COUNT(*) FROM user_sessions WHERE user_id = ?", user)
		prune(t, "sessions", 1, true, 1, 1, false)
		count(t, 1, "SELECT COUNT(*) FROM user_sessions WHERE user_id = ? AND expires_at > UTC_TIMESTAMP()", user)
	})

	t.Run("lockouts", func(t *testing.T) {
		exec(t, `INSERT INTO auth_login_lockouts (username_or_email_norm, ip_address, window_started_at, last_failed_at, locked_until)
VALUES ('control-data', '192.0.2.1', ?, ?, NULL), ('control-data', '192.0.2.2', ?, ?, ?)`, old, old, old, old, future)
		prune(t, "lockouts", 10, true, 1, 1, false)
		count(t, 1, "SELECT COUNT(*) FROM auth_login_lockouts WHERE username_or_email_norm = 'control-data' AND locked_until > UTC_TIMESTAMP(6)")
	})

	t.Run("idempotency", func(t *testing.T) {
		exec(t, `INSERT INTO idempotency_keys (scope, idempotency_key, status, expires_at, execution_started_at)
VALUES ('control-data','known','completed',?,NULL), ('control-data','unknown','completed',?,?),
       ('control-data','started','started',?,NULL), ('control-data','valid','completed',?,NULL)`, old, old, old, old, future)
		prune(t, "idempotency", 10, true, 1, 1, false)
		count(t, 3, "SELECT COUNT(*) FROM idempotency_keys WHERE scope = 'control-data' AND idempotency_key <> 'known'")
	})

	t.Run("activity", func(t *testing.T) {
		exec(t, `INSERT INTO user_activity_log (action, resource_type, created_at)
VALUES ('control-data','control-data',?), ('control-data','control-data',?)`, old, recent)
		prune(t, "activity", 10, true, 1, 1, false)
		count(t, 1, "SELECT COUNT(*) FROM user_activity_log WHERE action = 'control-data' AND created_at >= ?", before)
	})

	t.Run("webhooks", func(t *testing.T) {
		endpoint := exec(t, "INSERT INTO system_webhook_endpoints (name, url) VALUES ('control-data', 'https://example.test')")
		for _, next := range []any{nil, future, nil} {
			exec(t, `INSERT INTO system_webhook_deliveries (
endpoint_id, endpoint_name, endpoint_url, endpoint_scope, alert_id, webhook_event, status, attempted_at, next_attempt_at)
VALUES (?, 'control-data', 'https://example.test', 'managed', 1, 'fixture', 'failed', ?, ?)`, endpoint, old, next)
		}
		prune(t, "webhooks", 250, false, 1, 0, false)
		prune(t, "webhooks", 250, true, 1, 1, false)
		count(t, 2, "SELECT COUNT(*) FROM system_webhook_deliveries WHERE endpoint_id = ?", endpoint)
		count(t, 1, "SELECT COUNT(*) FROM system_webhook_deliveries WHERE endpoint_id = ? AND next_attempt_at = ?", endpoint, future.Truncate(time.Second))
		prune(t, "webhooks", 250, true, 0, 0, false)
	})

	t.Run("bulk jobs", func(t *testing.T) {
		job := exec(t, `INSERT INTO bulk_operation_jobs
(operation_kind, scope_kind, scope_id, created_by_user_id, status, created_at, completed_at)
VALUES ('control-data', 'system', 1, 1, 'completed', ?, ?)`, old, old)
		exec(t, `INSERT INTO bulk_operation_jobs
(operation_kind, scope_kind, scope_id, created_by_user_id, status, created_at)
VALUES ('control-data', 'system', 1, 1, 'running', ?)`, old)
		exec(t, `INSERT INTO bulk_operation_job_items (job_id, resource_kind, resource_id, result_message) VALUES (?, 'fixture', 1, ''), (?, 'fixture', 2, '')`, job, job)
		prune(t, "bulk-jobs", 2, true, 3, 0, true)
		count(t, 2, "SELECT COUNT(*) FROM bulk_operation_job_items WHERE job_id = ?", job)
		prune(t, "bulk-jobs", 3, true, 3, 3, false)
		count(t, 0, "SELECT COUNT(*) FROM bulk_operation_job_items WHERE job_id = ?", job)
		count(t, 1, "SELECT COUNT(*) FROM bulk_operation_jobs WHERE operation_kind = 'control-data' AND status = 'running'")
	})

	all, err := repo.Measure(ctx, "")
	if err != nil || len(all) != 6 {
		t.Fatalf("inventory=%+v err=%v", all, err)
	}
}
