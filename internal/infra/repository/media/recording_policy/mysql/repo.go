package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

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
	return &Repository{db: db.WithRepository("media_recording_policy")}
}

func (r *Repository) List(ctx context.Context) ([]domainmedia.RecordingPolicy, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  id, name, description, enabled, status, retention_days, start_time, end_time, days_of_week,
  created_by_user_id, updated_by_user_id, created_at, updated_at
FROM recording_policies
ORDER BY updated_at DESC, id DESC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainmedia.RecordingPolicy, 0)
	for rows.Next() {
		item, err := scanRecordingPolicy(rows)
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

func (r *Repository) Replace(ctx context.Context, items []domainmedia.RecordingPolicyParams) ([]domainmedia.RecordingPolicy, error) {
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM recording_policies`); err != nil {
			return err
		}

		for _, item := range items {
			daysJSON, err := json.Marshal(item.DaysOfWeek)
			if err != nil {
				return err
			}

			createdAt := item.CreatedAt.UTC()
			if item.CreatedAt.IsZero() {
				createdAt = time.Now().UTC()
			}
			updatedAt := item.UpdatedAt.UTC()
			if item.UpdatedAt.IsZero() {
				updatedAt = createdAt
			}

			if _, err := tx.ExecContext(ctx, `
INSERT INTO recording_policies (
  id, name, description, enabled, status, retention_days, start_time, end_time, days_of_week,
  created_by_user_id, updated_by_user_id, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
				nullUint64(item.ID, item.ID != 0),
				item.Name,
				item.Description,
				item.Enabled,
				item.Status,
				nullUint32(item.RetentionDays, item.RetentionDays != 0),
				item.StartTime,
				item.EndTime,
				string(daysJSON),
				item.CreatedBy,
				item.UpdatedBy,
				createdAt,
				updatedAt,
			); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return r.List(ctx)
}

func scanRecordingPolicy(scanner interface {
	Scan(dest ...any) error
}) (domainmedia.RecordingPolicy, error) {
	var (
		item          domainmedia.RecordingPolicy
		description   string
		retentionDays sql.NullInt64
		daysJSON      string
	)
	if err := scanner.Scan(
		&item.ID,
		&item.Name,
		&description,
		&item.Enabled,
		&item.Status,
		&retentionDays,
		&item.StartTime,
		&item.EndTime,
		&daysJSON,
		&item.CreatedBy,
		&item.UpdatedBy,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return domainmedia.RecordingPolicy{}, err
	}
	item.Description = description
	if retentionDays.Valid {
		item.RetentionDays = uint32(retentionDays.Int64)
	}
	if daysJSON != "" {
		if err := json.Unmarshal([]byte(daysJSON), &item.DaysOfWeek); err != nil {
			return domainmedia.RecordingPolicy{}, err
		}
	}
	if item.DaysOfWeek == nil {
		item.DaysOfWeek = []uint32{}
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
