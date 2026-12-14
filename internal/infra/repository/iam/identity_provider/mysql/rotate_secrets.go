package mysql

import (
	"context"
	"database/sql"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// RotateClientSecrets encrypts legacy secrets and reencrypts secrets using retired keys.
func (r *Repository) RotateClientSecrets(ctx context.Context) (int, error) {
	if r.secrets.activeKeyID == "" {
		return 0, portsiam.ErrIdentityProviderSecretUnavailable
	}
	count := 0
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		rows, err := tx.QueryContext(ctx, `
SELECT provider_key, client_secret, client_secret_key_id
FROM identity_providers
WHERE client_secret IS NOT NULL AND (client_secret_key_id IS NULL OR client_secret_key_id <> ?)
ORDER BY id
FOR UPDATE
`, r.secrets.activeKeyID)
		if err != nil {
			return err
		}
		defer rows.Close()

		type providerSecret struct {
			providerKey string
			value       string
			keyID       sql.NullString
		}
		var stored []providerSecret
		for rows.Next() {
			var item providerSecret
			if err := rows.Scan(&item.providerKey, &item.value, &item.keyID); err != nil {
				return err
			}
			stored = append(stored, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}

		for _, item := range stored {
			secret, err := r.secrets.decrypt(item.providerKey, item.value, item.keyID.String)
			if err != nil {
				return err
			}
			if err := r.saveEncryptedSecret(ctx, tx, item.providerKey, secret); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
