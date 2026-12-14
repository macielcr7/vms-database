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

// RecordProgress coordinates result writes, counters and completion through the locked job row.
func (r *Repository) RecordProgress(ctx context.Context, jobID uint64, params portsmedia.BulkOperationJobProgressParams) (domainmedia.BulkOperationJob, error) {
	return r.withJobSnapshot(ctx, false, func(tx *mysqldb.Tx) (domainmedia.BulkOperationJob, error) {
		return recordProgress(ctx, tx, jobID, params)
	})
}

func recordProgress(ctx context.Context, tx *mysqldb.Tx, jobID uint64, params portsmedia.BulkOperationJobProgressParams) (domainmedia.BulkOperationJob, error) {
	job := domainmedia.BulkOperationJob{ID: jobID}
	var completedAt sql.NullTime
	var transactionalProgress bool
	err := tx.QueryRowContext(ctx, `
SELECT status, status_message, total_items, processed_items, succeeded_items, failed_items, completed_at, transactional_progress
FROM bulk_operation_jobs WHERE id = ? FOR UPDATE`, jobID).Scan(
		&job.Status, &job.StatusMessage, &job.TotalItems, &job.ProcessedItems, &job.SucceededItems, &job.FailedItems,
		&completedAt, &transactionalProgress,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domainmedia.BulkOperationJob{}, portscommon.ErrNotFound
	}
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	if job.Status == "pending" || (!transactionalProgress && job.Status != "running") {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: job must be running to begin recording progress", portsmedia.ErrBulkOperationJobProgressConflict)
	}
	if !transactionalProgress {
		if err := initializeProgressCounters(ctx, tx, &job); err != nil {
			return domainmedia.BulkOperationJob{}, err
		}
	}

	changes, err := planItemResults(ctx, tx, &job, params.Items)
	if err != nil {
		return domainmedia.BulkOperationJob{}, err
	}
	finalizing := false
	if params.Completion != nil {
		if job.ProcessedItems != job.TotalItems {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: job still has unfinished items", portsmedia.ErrBulkOperationJobProgressConflict)
		}
		finalStatus := completedJobStatus(job)
		if job.Status == "running" {
			job.Status = finalStatus
			job.StatusMessage = params.Completion.StatusMessage
			completedAt = sql.NullTime{Time: params.Completion.CompletedAt, Valid: true}
			finalizing = true
		} else if job.Status != finalStatus || job.StatusMessage != params.Completion.StatusMessage {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: job already has a different completion", portsmedia.ErrBulkOperationJobProgressConflict)
		}
	}
	if len(changes) > 0 {
		if err := writeItemResults(ctx, tx, jobID, params.ProcessedAt, changes); err != nil {
			return domainmedia.BulkOperationJob{}, err
		}
	}
	if !transactionalProgress || len(changes) > 0 || finalizing {
		if _, err := tx.ExecContext(ctx, `
UPDATE bulk_operation_jobs
SET processed_items = ?, succeeded_items = ?, failed_items = ?, status = ?, status_message = ?,
    completed_at = ?, transactional_progress = TRUE
WHERE id = ?`, job.ProcessedItems, job.SucceededItems, job.FailedItems, job.Status, job.StatusMessage, completedAt, jobID); err != nil {
			return domainmedia.BulkOperationJob{}, err
		}
	}
	return getBulkOperationJob(ctx, tx, jobID, nil)
}

func completedJobStatus(job domainmedia.BulkOperationJob) string {
	if job.FailedItems == 0 {
		return "completed"
	}
	if job.SucceededItems == 0 {
		return "failed"
	}
	return "partial"
}

func initializeProgressCounters(ctx context.Context, tx *mysqldb.Tx, job *domainmedia.BulkOperationJob) error {
	// A running job may already have results written by a legacy client.
	var total, skipped uint32
	if err := tx.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(status = 'completed'), 0), COALESCE(SUM(status = 'failed'), 0), COALESCE(SUM(status = 'skipped'), 0)
FROM bulk_operation_job_items WHERE job_id = ?`, job.ID).Scan(&total, &job.SucceededItems, &job.FailedItems, &skipped); err != nil {
		return err
	}
	if total != job.TotalItems || skipped != 0 {
		return fmt.Errorf("%w: existing item set or statuses do not match the progress protocol", portsmedia.ErrBulkOperationJobProgressConflict)
	}
	job.ProcessedItems = job.SucceededItems + job.FailedItems
	return nil
}

type progressItemKey struct {
	kind string
	id   uint64
}

type progressItem struct {
	id      uint64
	status  string
	message string
}

func planItemResults(ctx context.Context, tx *mysqldb.Tx, job *domainmedia.BulkOperationJob, results []portsmedia.BulkOperationJobItemResult) ([]progressItem, error) {
	if len(results) == 0 {
		return nil, nil
	}
	stored, err := lockProgressItems(ctx, tx, job.ID, results)
	if err != nil {
		return nil, err
	}
	changes := make([]progressItem, 0, len(results))
	for _, result := range results {
		current, exists := stored[progressItemKey{kind: result.ResourceKind, id: result.ResourceID}]
		if !exists {
			return nil, fmt.Errorf("%w: job item %s/%d", portscommon.ErrNotFound, result.ResourceKind, result.ResourceID)
		}
		if current.status == result.Status && current.message == result.ResultMessage {
			continue
		}
		if job.Status != "running" || (current.status != "pending" && current.status != "running") {
			return nil, fmt.Errorf("%w: item %s/%d cannot change to the requested result", portsmedia.ErrBulkOperationJobProgressConflict, result.ResourceKind, result.ResourceID)
		}
		changes = append(changes, progressItem{id: current.id, status: result.Status, message: result.ResultMessage})
		job.ProcessedItems++
		if result.Status == "completed" {
			job.SucceededItems++
		} else {
			job.FailedItems++
		}
	}
	return changes, nil
}

func lockProgressItems(ctx context.Context, tx *mysqldb.Tx, jobID uint64, results []portsmedia.BulkOperationJobItemResult) (map[progressItemKey]progressItem, error) {
	args := make([]any, 1, 1+2*len(results))
	args[0] = jobID
	for _, result := range results {
		args = append(args, result.ResourceKind, result.ResourceID)
	}
	conditions := strings.Repeat("(resource_kind = ? AND resource_id = ?) OR ", len(results)-1) + "(resource_kind = ? AND resource_id = ?)"
	rows, err := tx.QueryContext(ctx, `
SELECT id, resource_kind, resource_id, status, IF(status IN ('completed', 'failed'), result_message, '')
FROM bulk_operation_job_items
WHERE job_id = ? AND (`+conditions+`) FOR UPDATE`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make(map[progressItemKey]progressItem, len(results))
	for rows.Next() {
		var key progressItemKey
		var current progressItem
		if err := rows.Scan(&current.id, &key.kind, &key.id, &current.status, &current.message); err != nil {
			return nil, err
		}
		items[key] = current
	}
	return items, rows.Err()
}

func writeItemResults(ctx context.Context, tx *mysqldb.Tx, jobID uint64, processedAt time.Time, items []progressItem) error {
	caseClauses := strings.Repeat(" WHEN ? THEN ?", len(items)) + " END"
	itemIDs := strings.Repeat("?, ", len(items)-1) + "?"
	args := make([]any, 0, len(items)*5+2)
	for _, item := range items {
		args = append(args, item.id, item.status)
	}
	for _, item := range items {
		args = append(args, item.id, item.message)
	}
	args = append(args, processedAt, jobID)
	for _, item := range items {
		args = append(args, item.id)
	}
	result, err := tx.ExecContext(ctx, `
UPDATE bulk_operation_job_items
SET status = CASE id`+caseClauses+`, result_message = CASE id`+caseClauses+`, processed_at = ?, updated_at = CURRENT_TIMESTAMP
WHERE job_id = ? AND id IN (`+itemIDs+`)`, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != int64(len(items)) {
		return fmt.Errorf("%w: updated %d of %d items", portsmedia.ErrBulkOperationJobProgressConflict, affected, len(items))
	}
	return nil
}
