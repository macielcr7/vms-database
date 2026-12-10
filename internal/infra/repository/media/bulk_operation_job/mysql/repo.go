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
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()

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

		args := make([]any, 0, len(p.Items)*5)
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

	if err := tx.Commit(); err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	tx = nil

	return r.Get(ctx, uint64(jobID))
}

func (r *Repository) Get(ctx context.Context, id uint64) (domainmedia.BulkOperationJob, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, operation_kind, scope_kind, scope_id, created_by_user_id, status, status_message,
  COALESCE(CAST(request_payload_json AS CHAR), ''), total_items, processed_items,
  succeeded_items, failed_items, started_at, completed_at, created_at, updated_at
FROM bulk_operation_jobs
WHERE id = ?
`, id)

	job, err := scanBulkOperationJob(row)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}

	items, err := r.listItems(ctx, job.ID)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	job.Items = items
	return job, nil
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

	query := `
SELECT
  id, operation_kind, scope_kind, scope_id, created_by_user_id, status, status_message,
  COALESCE(CAST(request_payload_json AS CHAR), ''), total_items, processed_items,
  succeeded_items, failed_items, started_at, completed_at, created_at, updated_at
FROM bulk_operation_jobs` + whereSQL + `
ORDER BY ` + buildBulkOperationJobOrder(p.Sort, p.Order) + `
LIMIT ? OFFSET ?`

	args = append(args, perPage, offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domainmedia.BulkOperationJob, 0)
	for rows.Next() {
		item, scanErr := scanBulkOperationJob(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) Update(ctx context.Context, id uint64, p portsmedia.BulkOperationJobUpdateParams) (domainmedia.BulkOperationJob, error) {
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
		return r.Get(ctx, id)
	}

	args = append(args, id)
	res, err := r.db.ExecContext(ctx, `
UPDATE bulk_operation_jobs
SET `+strings.Join(setClauses, ", ")+`
WHERE id = ?
`, args...)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	if affected == 0 {
		return domainmedia.BulkOperationJob{}, portscommon.ErrNotFound
	}
	return r.Get(ctx, id)
}

func (r *Repository) UpdateItem(ctx context.Context, jobID uint64, resourceKind string, resourceID uint64, p portsmedia.BulkOperationJobItemUpdateParams) (domainmedia.BulkOperationJobItem, error) {
	res, err := r.db.ExecContext(ctx, `
UPDATE bulk_operation_job_items
SET status = ?, result_message = ?, processed_at = ?, updated_at = CURRENT_TIMESTAMP
WHERE job_id = ? AND resource_kind = ? AND resource_id = ?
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
		return domainmedia.BulkOperationJobItem{}, portscommon.ErrNotFound
	}

	row := r.db.QueryRowContext(ctx, `
SELECT
  id, job_id, resource_kind, resource_id, status, result_message, processed_at, created_at, updated_at
FROM bulk_operation_job_items
WHERE job_id = ? AND resource_kind = ? AND resource_id = ?
`, jobID, resourceKind, resourceID)
	return scanBulkOperationJobItem(row)
}

func (r *Repository) listItems(ctx context.Context, jobID uint64) ([]domainmedia.BulkOperationJobItem, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  id, job_id, resource_kind, resource_id, status, result_message, processed_at, created_at, updated_at
FROM bulk_operation_job_items
WHERE job_id = ?
ORDER BY id ASC
`, jobID)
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
