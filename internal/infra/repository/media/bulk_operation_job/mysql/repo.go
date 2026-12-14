package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

type jobQueries interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*mysqldb.Rows, error)
	QueryRowContext(context.Context, string, ...any) mysqldb.RowScanner
}

const jobSummarySelect = `
SELECT
  id, operation_kind, scope_kind, scope_id, created_by_user_id, status, status_message,
  COALESCE(CAST(request_payload_json AS CHAR), ''), total_items, processed_items,
  succeeded_items, failed_items, started_at, completed_at, created_at, updated_at
FROM bulk_operation_jobs`

const jobSummaryByID = jobSummarySelect + " WHERE id = ?"

// Leave room in the gRPC response for metadata and protobuf overhead on up to 100 jobs.
const maxSummaryPagePayloadBytes = 3 * 1024 * 1024

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("media_bulk_operation_job")}
}

func (r *Repository) Create(ctx context.Context, p portsmedia.BulkOperationJobCreateParams) (domainmedia.BulkOperationJob, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
INSERT INTO bulk_operation_jobs (
  operation_kind, scope_kind, scope_id, created_by_user_id, status, status_message,
  request_payload_json, total_items, processed_items, succeeded_items, failed_items
) VALUES (?, ?, ?, ?, 'pending', '', NULLIF(?, ''), ?, 0, 0, 0)
`,
		p.OperationKind,
		p.ScopeKind,
		p.ScopeID,
		p.CreatedByUserID,
		p.RequestPayload,
		len(p.Items),
	)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return domainmedia.BulkOperationJob{}, portscommon.ErrConflict
		}
		return domainmedia.BulkOperationJob{}, err
	}

	jobID, err := res.LastInsertId()
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}

	if len(p.Items) > 0 {
		builder := strings.Builder{}
		builder.WriteString(`
INSERT INTO bulk_operation_job_items (
  job_id, resource_kind, resource_id, status, result_message
) VALUES `)

		args := make([]any, 0, len(p.Items)*3)
		for idx, item := range p.Items {
			if idx > 0 {
				builder.WriteString(",")
			}
			builder.WriteString("(?, ?, ?, 'pending', '')")
			args = append(args, jobID, item.ResourceKind, item.ResourceID)
		}
		if _, err := tx.ExecContext(ctx, builder.String(), args...); err != nil {
			if mysqldb.IsDuplicateKeyErr(err) {
				return domainmedia.BulkOperationJob{}, portscommon.ErrConflict
			}
			return domainmedia.BulkOperationJob{}, err
		}
	}

	job, err := getBulkOperationJob(ctx, tx, uint64(jobID), p.InlineBudget)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	return job, nil
}

func (r *Repository) Get(ctx context.Context, id uint64, inlineBudget *portsmedia.BulkOperationJobInlineBudget) (domainmedia.BulkOperationJob, error) {
	if inlineBudget == nil {
		return getBulkOperationJob(ctx, r.db, id, nil)
	}
	return r.withJobSnapshot(ctx, true, func(tx *mysqldb.Tx) (domainmedia.BulkOperationJob, error) {
		return getBulkOperationJob(ctx, tx, id, inlineBudget)
	})
}

func (r *Repository) withJobSnapshot(ctx context.Context, readOnly bool, operation func(*mysqldb.Tx) (domainmedia.BulkOperationJob, error)) (domainmedia.BulkOperationJob, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: readOnly})
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	defer func() { _ = tx.Rollback() }()

	job, err := operation(tx)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	return job, nil
}

func getBulkOperationJob(ctx context.Context, db jobQueries, id uint64, inlineBudget *portsmedia.BulkOperationJobInlineBudget) (domainmedia.BulkOperationJob, error) {
	job, err := scanBulkOperationJob(db.QueryRowContext(ctx, jobSummaryByID, id))
	if err != nil || inlineBudget == nil {
		return job, err
	}

	remaining := inlineBudget.MaxBytes - inlineBudget.SummaryBytes(job)
	if remaining < 0 {
		return domainmedia.BulkOperationJob{}, portsmedia.ErrBulkOperationJobInlineTooLarge
	}
	var afterID uint64
	for {
		items, err := listBulkOperationJobItems(ctx, db, id, afterID, portsmedia.MaxBulkOperationJobItemPage+1)
		if err != nil {
			return domainmedia.BulkOperationJob{}, err
		}
		hasMore := len(items) > portsmedia.MaxBulkOperationJobItemPage
		if hasMore {
			items = items[:portsmedia.MaxBulkOperationJobItemPage]
		}
		for _, item := range items {
			remaining -= inlineBudget.ItemBytes(item)
			if remaining < 0 || len(job.Items) == portsmedia.MaxBulkOperationJobItems {
				return domainmedia.BulkOperationJob{}, portsmedia.ErrBulkOperationJobInlineTooLarge
			}
			job.Items = append(job.Items, item)
		}
		if !hasMore {
			return job, nil
		}
		afterID = items[len(items)-1].ID
	}
}

func (r *Repository) List(ctx context.Context, filter portsmedia.BulkOperationJobListFilter, p portscommon.Pagination) ([]domainmedia.BulkOperationJob, uint64, error) {
	page := portscommon.NormalizePage(p.Page)
	perPage := portscommon.NormalizePerPage(p.PerPage)
	offset := (page - 1) * perPage

	whereSQL, args := buildBulkOperationJobFilters(filter)

	countQuery := "SELECT COUNT(*) FROM bulk_operation_jobs" + whereSQL
	var total uint64
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := jobSummarySelect + whereSQL + `
ORDER BY ` + buildBulkOperationJobOrder(p.Sort, p.Order) + `
LIMIT ? OFFSET ?`

	args = append(args, perPage, offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domainmedia.BulkOperationJob, 0)
	payloadBytes := 0
	for rows.Next() {
		item, scanErr := scanBulkOperationJob(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		payloadBytes += len(item.RequestPayload)
		if payloadBytes > maxSummaryPagePayloadBytes {
			return nil, 0, portsmedia.ErrBulkOperationJobPageTooLarge
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) Update(ctx context.Context, id uint64, p portsmedia.BulkOperationJobUpdateParams) (domainmedia.BulkOperationJob, error) {
	if p.InlineBudget == nil {
		return updateBulkOperationJob(ctx, r.db, id, p)
	}
	return r.withJobSnapshot(ctx, false, func(tx *mysqldb.Tx) (domainmedia.BulkOperationJob, error) {
		return updateBulkOperationJob(ctx, tx, id, p)
	})
}

func updateBulkOperationJob(ctx context.Context, db jobQueries, id uint64, p portsmedia.BulkOperationJobUpdateParams) (domainmedia.BulkOperationJob, error) {
	setClauses := make([]string, 0, 8)
	args := make([]any, 0, 9)

	if p.Status != nil {
		setClauses = append(setClauses, "status = ?")
		args = append(args, *p.Status)
	}
	if p.StatusMessage != nil {
		setClauses = append(setClauses, "status_message = ?")
		args = append(args, *p.StatusMessage)
	}
	if p.TotalItems != nil {
		setClauses = append(setClauses, "total_items = ?")
		args = append(args, *p.TotalItems)
	}
	if p.ProcessedItems != nil {
		setClauses = append(setClauses, "processed_items = ?")
		args = append(args, *p.ProcessedItems)
	}
	if p.SucceededItems != nil {
		setClauses = append(setClauses, "succeeded_items = ?")
		args = append(args, *p.SucceededItems)
	}
	if p.FailedItems != nil {
		setClauses = append(setClauses, "failed_items = ?")
		args = append(args, *p.FailedItems)
	}
	if p.StartedAt != nil {
		setClauses = append(setClauses, "started_at = ?")
		args = append(args, nullTime(*p.StartedAt))
	}
	if p.CompletedAt != nil {
		setClauses = append(setClauses, "completed_at = ?")
		args = append(args, nullTime(*p.CompletedAt))
	}

	if len(setClauses) == 0 {
		return getBulkOperationJob(ctx, db, id, p.InlineBudget)
	}

	args = append(args, id)
	res, err := db.ExecContext(ctx, `
UPDATE bulk_operation_jobs
SET `+strings.Join(setClauses, ", ")+`
WHERE id = ? AND transactional_progress = FALSE
`, args...)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	if affected == 0 {
		return domainmedia.BulkOperationJob{}, legacyProgressUpdateError(ctx, db, id)
	}
	return getBulkOperationJob(ctx, db, id, p.InlineBudget)
}

func (r *Repository) UpdateItem(ctx context.Context, jobID uint64, resourceKind string, resourceID uint64, p portsmedia.BulkOperationJobItemUpdateParams) (domainmedia.BulkOperationJobItem, error) {
	// Lock the job before the item, in the same order as RecordProgress.
	res, err := r.db.ExecContext(ctx, `
UPDATE bulk_operation_jobs AS job
STRAIGHT_JOIN bulk_operation_job_items AS item ON item.job_id = job.id
SET item.status = ?, item.result_message = ?, item.processed_at = ?, item.updated_at = CURRENT_TIMESTAMP
WHERE job.id = ? AND item.resource_kind = ? AND item.resource_id = ? AND job.transactional_progress = FALSE
`,
		p.Status,
		p.ResultMessage,
		nullTimePtr(p.ProcessedAt),
		jobID,
		resourceKind,
		resourceID,
	)
	if err != nil {
		return domainmedia.BulkOperationJobItem{}, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return domainmedia.BulkOperationJobItem{}, err
	}
	if affected == 0 {
		return domainmedia.BulkOperationJobItem{}, legacyProgressUpdateError(ctx, r.db, jobID)
	}

	row := r.db.QueryRowContext(ctx, `
SELECT
  id, job_id, resource_kind, resource_id, status, result_message, processed_at, created_at, updated_at
FROM bulk_operation_job_items
WHERE job_id = ? AND resource_kind = ? AND resource_id = ?
`, jobID, resourceKind, resourceID)
	return scanBulkOperationJobItem(row)
}

func legacyProgressUpdateError(ctx context.Context, db jobQueries, jobID uint64) error {
	var transactionalProgress bool
	err := db.QueryRowContext(ctx, "SELECT transactional_progress FROM bulk_operation_jobs WHERE id = ?", jobID).Scan(&transactionalProgress)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrNotFound
	}
	if err != nil {
		return err
	}
	if transactionalProgress {
		return fmt.Errorf("%w: job uses transactional progress", portsmedia.ErrBulkOperationJobProgressConflict)
	}
	return portscommon.ErrNotFound
}

func (r *Repository) ListItems(ctx context.Context, jobID, afterItemID uint64, limit uint32) ([]domainmedia.BulkOperationJobItem, error) {
	items, err := listBulkOperationJobItems(ctx, r.db, jobID, afterItemID, min(limit, portsmedia.MaxBulkOperationJobItemPage+1))
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		var exists bool
		if err := r.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM bulk_operation_jobs WHERE id = ?)", jobID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, portscommon.ErrNotFound
		}
	}
	return items, nil
}

func listBulkOperationJobItems(ctx context.Context, db jobQueries, jobID, afterItemID uint64, limit uint32) ([]domainmedia.BulkOperationJobItem, error) {
	rows, err := db.QueryContext(ctx, `
SELECT
  id, job_id, resource_kind, resource_id, status, result_message, processed_at, created_at, updated_at
FROM bulk_operation_job_items
WHERE job_id = ? AND id > ?
ORDER BY id ASC
LIMIT ?
`, jobID, afterItemID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainmedia.BulkOperationJobItem, 0)
	for rows.Next() {
		item, scanErr := scanBulkOperationJobItem(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func buildBulkOperationJobFilters(filter portsmedia.BulkOperationJobListFilter) (string, []any) {
	conditions := make([]string, 0, 6)
	args := make([]any, 0, 6)

	if value := strings.TrimSpace(filter.OperationKind); value != "" {
		conditions = append(conditions, "operation_kind = ?")
		args = append(args, value)
	}
	if value := strings.TrimSpace(filter.ScopeKind); value != "" {
		conditions = append(conditions, "scope_kind = ?")
		args = append(args, value)
	}
	if filter.ScopeID != 0 {
		conditions = append(conditions, "scope_id = ?")
		args = append(args, filter.ScopeID)
	}
	if value := strings.TrimSpace(filter.Status); value != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, value)
	}
	if filter.CreatedByUserID != 0 {
		conditions = append(conditions, "created_by_user_id = ?")
		args = append(args, filter.CreatedByUserID)
	}
	if value := strings.TrimSpace(filter.Query); value != "" {
		conditions = append(conditions, "(status_message LIKE ? OR operation_kind LIKE ?)")
		args = append(args, "%"+value+"%", "%"+value+"%")
	}

	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func buildBulkOperationJobOrder(sort, order string) string {
	column := "created_at"
	switch strings.TrimSpace(sort) {
	case "id":
		column = "id"
	case "status":
		column = "status"
	case "processed_items":
		column = "processed_items"
	case "updated_at":
		column = "updated_at"
	case "created_at":
		column = "created_at"
	}

	direction := "DESC"
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		direction = "ASC"
	}
	return fmt.Sprintf("%s %s, id %s", column, direction, direction)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBulkOperationJob(row rowScanner) (domainmedia.BulkOperationJob, error) {
	var (
		item        domainmedia.BulkOperationJob
		startedAt   sql.NullTime
		completedAt sql.NullTime
	)

	if err := row.Scan(
		&item.ID,
		&item.OperationKind,
		&item.ScopeKind,
		&item.ScopeID,
		&item.CreatedByUserID,
		&item.Status,
		&item.StatusMessage,
		&item.RequestPayload,
		&item.TotalItems,
		&item.ProcessedItems,
		&item.SucceededItems,
		&item.FailedItems,
		&startedAt,
		&completedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.BulkOperationJob{}, portscommon.ErrNotFound
		}
		return domainmedia.BulkOperationJob{}, err
	}

	if startedAt.Valid {
		item.StartedAt = startedAt.Time
	}
	if completedAt.Valid {
		item.CompletedAt = completedAt.Time
	}
	return item, nil
}

func scanBulkOperationJobItem(row rowScanner) (domainmedia.BulkOperationJobItem, error) {
	var (
		item        domainmedia.BulkOperationJobItem
		processedAt sql.NullTime
	)
	if err := row.Scan(
		&item.ID,
		&item.JobID,
		&item.ResourceKind,
		&item.ResourceID,
		&item.Status,
		&item.ResultMessage,
		&processedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.BulkOperationJobItem{}, portscommon.ErrNotFound
		}
		return domainmedia.BulkOperationJobItem{}, err
	}
	if processedAt.Valid {
		item.ProcessedAt = processedAt.Time
	}
	return item, nil
}

func nullTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func nullTimePtr(value *time.Time) any {
	if value == nil || value.IsZero() {
		return nil
	}
	return *value
}
