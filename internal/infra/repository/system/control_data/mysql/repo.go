package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	mediarepo "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const (
	maxRowsPerBatch = 1000
	maxJobRows      = mediarepo.MaxBulkOperationJobItems + 1
)

type dataset struct {
	table     string
	timestamp string
	tie       string
	filter    string
}

// Identifiers and predicates in maintenance SQL come from this allowlist.
var datasets = map[string]dataset{
	"sessions":    {"user_sessions", "expires_at", "id", ""},
	"lockouts":    {"auth_login_lockouts", "last_failed_at", "username_or_email_norm, ip_address", " AND (locked_until IS NULL OR locked_until < ?)"},
	"idempotency": {"idempotency_keys", "expires_at", "id", " AND status IN ('completed', 'failed') AND execution_started_at IS NULL"},
	"activity":    {"user_activity_log", "created_at", "id", ""},
	"webhooks":    {"system_webhook_deliveries", "attempted_at", "id", ""},
	"bulk-jobs":   {"bulk_operation_jobs", "created_at", "id", ""},
}

var inventoryOrder = [...]string{"sessions", "lockouts", "idempotency", "activity", "webhooks", "bulk-jobs"}

// Inventory includes MySQL table size estimates and the oldest timestamp.
type Inventory struct {
	Class         string `json:"class"`
	EstimatedRows uint64 `json:"estimated_rows"`
	DataBytes     uint64 `json:"data_bytes"`
	IndexBytes    uint64 `json:"index_bytes"`
	Oldest        string `json:"oldest,omitempty"`
}

// Batch reports one bounded preview or deletion.
type Batch struct {
	Class          string    `json:"class"`
	Before         time.Time `json:"before"`
	Limit          int       `json:"limit"`
	Applied        bool      `json:"applied"`
	Matched        int64     `json:"matched"`
	Deleted        int64     `json:"deleted"`
	BudgetExceeded bool      `json:"budget_exceeded,omitempty"`
}

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	return &Repository{db: db.WithRepository("control_data")}
}

// Measure reads table estimates without counting every row.
func (r *Repository) Measure(ctx context.Context, class string) ([]Inventory, error) {
	classes := inventoryOrder[:]
	if class != "" {
		if _, ok := datasets[class]; !ok {
			return nil, fmt.Errorf("unknown control-data class %q", class)
		}
		classes = []string{class}
	}

	result := make([]Inventory, 0, len(classes))
	for _, name := range classes {
		item := Inventory{Class: name}
		d := datasets[name]
		if err := r.db.QueryRowContext(ctx, `
SELECT COALESCE(TABLE_ROWS, 0), COALESCE(DATA_LENGTH, 0), COALESCE(INDEX_LENGTH, 0)
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?
`, d.table).Scan(&item.EstimatedRows, &item.DataBytes, &item.IndexBytes); err != nil {
			return nil, err
		}
		if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(CAST(MIN("+d.timestamp+") AS CHAR), '') FROM "+d.table).
			Scan(&item.Oldest); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, nil
}

// Prune enforces a row budget and preserves work that can still be recovered.
func (r *Repository) Prune(ctx context.Context, class string, before time.Time, limit int, apply bool) (Batch, error) {
	d, ok := datasets[class]
	if !ok {
		return Batch{}, fmt.Errorf("unknown control-data class %q", class)
	}
	maxRows, defaultRows := maxRowsPerBatch, 250
	if class == "bulk-jobs" {
		maxRows, defaultRows = maxJobRows, maxJobRows
	}
	if limit == 0 {
		limit = defaultRows
	}
	if limit < 1 || limit > maxRows {
		return Batch{}, fmt.Errorf("limit must be between 1 and %d for %s", maxRows, class)
	}
	if before.IsZero() || before.After(time.Now()) {
		return Batch{}, errors.New("before must be a past timestamp")
	}
	result := Batch{Class: class, Before: before.UTC(), Limit: limit, Applied: apply}

	switch class {
	case "webhooks":
		return r.pruneWebhooks(ctx, result)
	case "bulk-jobs":
		return r.pruneJob(ctx, result)
	}

	where := " WHERE " + d.timestamp + " < ?" + d.filter + " ORDER BY " + d.timestamp + ", " + d.tie + " LIMIT ?"
	args := []any{result.Before}
	if class == "lockouts" {
		args = append(args, result.Before)
	}
	args = append(args, limit)
	if !apply {
		err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM (SELECT 1 FROM "+d.table+where+") AS eligible", args...).
			Scan(&result.Matched)
		return result, err
	}
	res, err := r.db.ExecContext(ctx, "DELETE FROM "+d.table+where, args...)
	if err != nil {
		return Batch{}, err
	}
	result.Deleted, err = res.RowsAffected()
	result.Matched = result.Deleted
	return result, err
}

const eligibleWebhooks = `
FROM system_webhook_deliveries AS d
WHERE d.attempted_at < ?
  AND d.next_attempt_at IS NULL AND d.retry_claimed_at IS NULL
  AND (d.endpoint_id IS NULL OR EXISTS (
    SELECT 1 FROM system_webhook_deliveries AS newer
    WHERE newer.endpoint_id = d.endpoint_id AND newer.id > d.id
  ))
ORDER BY d.attempted_at, d.endpoint_id, d.status, d.id
LIMIT ?
`

func (r *Repository) pruneWebhooks(ctx context.Context, result Batch) (Batch, error) {
	if !result.Applied {
		err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM (SELECT d.id "+eligibleWebhooks+") AS eligible",
			result.Before, result.Limit).Scan(&result.Matched)
		return result, err
	}
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT d.id "+eligibleWebhooks+" FOR UPDATE OF d", result.Before, result.Limit)
		if err != nil {
			return err
		}
		defer rows.Close()

		ids := make([]any, 0, result.Limit)
		for rows.Next() {
			var id uint64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil || len(ids) == 0 {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		markers := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		res, err := tx.ExecContext(ctx, "DELETE FROM system_webhook_deliveries WHERE id IN ("+markers+")", ids...)
		if err != nil {
			return err
		}
		result.Matched = int64(len(ids))
		result.Deleted, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return Batch{}, err
	}
	return result, nil
}

const eligibleJob = `
SELECT id FROM bulk_operation_jobs
WHERE status IN ('completed', 'failed', 'partial')
  AND created_at < ? AND completed_at < ?
ORDER BY created_at, id
LIMIT 1
`

func (r *Repository) pruneJob(ctx context.Context, result Batch) (Batch, error) {
	if !result.Applied {
		err := r.inspectOrPruneJob(ctx, r.db, &result)
		return result, err
	}
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		return r.inspectOrPruneJob(ctx, tx, &result)
	})
	if err != nil {
		return Batch{}, err
	}
	return result, nil
}

func (r *Repository) inspectOrPruneJob(ctx context.Context, db mysqldb.DBTX, result *Batch) error {
	query := eligibleJob
	if result.Applied {
		query += " FOR UPDATE"
	}
	var id uint64
	err := db.QueryRowContext(ctx, query, result.Before, result.Before).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var children int64
	err = db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM (
  SELECT id FROM bulk_operation_job_items WHERE job_id = ? ORDER BY id LIMIT ?
) AS bounded_items
`, id, result.Limit).Scan(&children)
	if err != nil {
		return err
	}
	result.Matched = children + 1
	result.BudgetExceeded = result.Matched > int64(result.Limit)
	if !result.Applied || result.BudgetExceeded {
		return nil
	}

	items, err := db.ExecContext(ctx, "DELETE FROM bulk_operation_job_items WHERE job_id = ?", id)
	if err != nil {
		return err
	}
	n, err := items.RowsAffected()
	if err != nil {
		return err
	}
	if n > children {
		return errors.New("job items changed during deletion")
	}
	job, err := db.ExecContext(ctx, "DELETE FROM bulk_operation_jobs WHERE id = ?", id)
	if err != nil {
		return err
	}
	j, err := job.RowsAffected()
	result.Deleted = n + j
	return err
}
