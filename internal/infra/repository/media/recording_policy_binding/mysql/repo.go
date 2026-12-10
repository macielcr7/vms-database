package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("media_recording_policy_binding")}
}

func (r *Repository) List(ctx context.Context, filter domainmedia.RecordingPolicyBindingListFilter) ([]domainmedia.RecordingPolicyBinding, error) {
	if len(filter.ScopeIDs) == 0 {
		return []domainmedia.RecordingPolicyBinding{}, nil
	}

	placeholders := make([]string, 0, len(filter.ScopeIDs))
	args := make([]any, 0, len(filter.ScopeIDs)+1)
	args = append(args, filter.ScopeKind)
	for _, scopeID := range filter.ScopeIDs {
		placeholders = append(placeholders, "?")
		args = append(args, scopeID)
	}

	query := fmt.Sprintf(`
SELECT
  id, scope_kind, scope_id, recording_policy_id, retention_days, created_by_user_id, updated_by_user_id, created_at, updated_at
FROM recording_policy_bindings
WHERE scope_kind = ?
  AND scope_id IN (%s)
ORDER BY scope_id ASC
`, strings.Join(placeholders, ", "))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainmedia.RecordingPolicyBinding, 0)
	for rows.Next() {
		item, err := scanRecordingPolicyBinding(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) Upsert(ctx context.Context, params domainmedia.RecordingPolicyBindingParams) (domainmedia.RecordingPolicyBinding, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO recording_policy_bindings (
  scope_kind, scope_id, recording_policy_id, retention_days, created_by_user_id, updated_by_user_id
) VALUES (?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  recording_policy_id = VALUES(recording_policy_id),
  retention_days = VALUES(retention_days),
  updated_by_user_id = VALUES(updated_by_user_id),
  updated_at = UTC_TIMESTAMP()
`,
		params.ScopeKind,
		params.ScopeID,
		nullUint64(params.RecordingPolicyID, params.RecordingPolicyID != 0),
		nullUint32(params.RetentionDays, params.RetentionDays != 0),
		params.CreatedBy,
		params.UpdatedBy,
	)
	if err != nil {
		return domainmedia.RecordingPolicyBinding{}, err
	}

	insertedID, err := res.LastInsertId()
	if err == nil && insertedID > 0 {
		return r.getByID(ctx, uint64(insertedID))
	}
	return r.getByScope(ctx, params.ScopeKind, params.ScopeID)
}

func (r *Repository) Delete(ctx context.Context, scopeKind string, scopeID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
DELETE FROM recording_policy_bindings
WHERE scope_kind = ? AND scope_id = ?
`, scopeKind, scopeID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) getByID(ctx context.Context, bindingID uint64) (domainmedia.RecordingPolicyBinding, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, scope_kind, scope_id, recording_policy_id, retention_days, created_by_user_id, updated_by_user_id, created_at, updated_at
FROM recording_policy_bindings
WHERE id = ?
`, bindingID)
	return scanRecordingPolicyBinding(row)
}

func (r *Repository) getByScope(ctx context.Context, scopeKind string, scopeID uint64) (domainmedia.RecordingPolicyBinding, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, scope_kind, scope_id, recording_policy_id, retention_days, created_by_user_id, updated_by_user_id, created_at, updated_at
FROM recording_policy_bindings
WHERE scope_kind = ? AND scope_id = ?
`, scopeKind, scopeID)
	return scanRecordingPolicyBinding(row)
}

func scanRecordingPolicyBinding(scanner interface {
	Scan(dest ...any) error
}) (domainmedia.RecordingPolicyBinding, error) {
	var (
		item              domainmedia.RecordingPolicyBinding
		recordingPolicyID sql.NullInt64
		retentionDays     sql.NullInt64
	)
	if err := scanner.Scan(
		&item.ID,
		&item.ScopeKind,
		&item.ScopeID,
		&recordingPolicyID,
		&retentionDays,
		&item.CreatedBy,
		&item.UpdatedBy,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return domainmedia.RecordingPolicyBinding{}, err
	}
	if recordingPolicyID.Valid {
		item.RecordingPolicyID = uint64(recordingPolicyID.Int64)
	}
	if retentionDays.Valid {
		item.RetentionDays = uint32(retentionDays.Int64)
	}
	return item, nil
}

func nullUint64(value uint64, valid bool) sql.NullInt64 {
	if !valid {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}

func nullUint32(value uint32, valid bool) sql.NullInt64 {
	if !valid {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}
