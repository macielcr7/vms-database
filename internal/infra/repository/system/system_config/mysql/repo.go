package mysql

import (
	"context"
	"database/sql"
	"errors"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("system_config")}
}

func (r *Repository) GetValueByKey(ctx context.Context, key string) (string, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT value
FROM system_config
WHERE `+"`key`"+` = ?
  AND is_encrypted = 0
`, key)

	var value string
	err := row.Scan(&value)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", portscommon.ErrNotFound
		}
		return "", err
	}
	return value, nil
}

func (r *Repository) SetValueByKey(ctx context.Context, key, value string) error {
	result, err := r.db.ExecContext(ctx, `
UPDATE system_config
SET value = ?
WHERE `+"`key`"+` = ?
  AND is_encrypted = 0
`, value, key)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return portscommon.ErrNotFound
	}
	return nil
}
