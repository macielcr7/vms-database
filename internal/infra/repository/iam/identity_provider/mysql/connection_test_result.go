package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// RecordConnectionTest stores the result if the tested configuration is still current.
func (r *Repository) RecordConnectionTest(ctx context.Context, providerKey string, testedAt time.Time, success bool, message string) error {
	testedAt = testedAt.UTC().Truncate(time.Microsecond)
	return mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var id uint64
		var updatedAt time.Time
		var lastTestAt sql.NullTime
		var metadataOnly bool
		err := tx.QueryRowContext(ctx, `
SELECT id, updated_at, last_test_at, metadata_only FROM identity_providers WHERE provider_key = ? FOR UPDATE
`, providerKey).Scan(&id, &updatedAt, &lastTestAt, &metadataOnly)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrNotFound
		}
		if err != nil {
			return err
		}
		if metadataOnly || testedAt.Before(updatedAt) || (lastTestAt.Valid && testedAt.Before(lastTestAt.Time)) {
			return portscommon.ErrConflict
		}
		_, err = tx.ExecContext(ctx, `
UPDATE identity_providers
SET last_test_at = ?, last_test_success = ?, last_test_message = ?, updated_at = updated_at
WHERE id = ?
`, testedAt, success, nullString(message), id)
		return err
	})
}
