package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("idempotency_key")}
}

func (r *Repository) Acquire(ctx context.Context, scope, key, requestHash, ownerToken string, ttlSeconds uint32) (portsid.AcquireOutput, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(time.Duration(ttlSeconds) * time.Second)

	var out portsid.AcquireOutput
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		_, err := tx.ExecContext(ctx, `
INSERT INTO idempotency_keys (scope, idempotency_key, request_hash, owner_token, status, expires_at)
VALUES (?, ?, ?, ?, 'started', ?)
`,
			scope,
			key,
			sql.NullString{String: requestHash, Valid: stringsTrimNotEmpty(requestHash)},
			ownerToken,
			expiresAt,
		)
		if err == nil {
			out.Result = portsid.AcquireResultAcquired
			out.Record = idempotency.Key{
				Scope:       scope,
				Key:         key,
				RequestHash: requestHash,
				Status:      "started",
				ExpiresAt:   expiresAt,
				CreatedAt:   now,
			}
			return nil
		}
		if !(isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err)) {
			return err
		}

		var (
			rowScope        string
			rowKey          string
			rowRequestHash  sql.NullString
			rowOwnerToken   sql.NullString
			rowStatus       string
			rowResponseJSON []byte
			rowExpiresAt    time.Time
			rowCreatedAt    sql.NullTime
		)

		err = tx.QueryRowContext(ctx, `
SELECT scope, idempotency_key, request_hash, owner_token, status, response_json, expires_at, created_at
FROM idempotency_keys
WHERE scope = ? AND idempotency_key = ?
FOR UPDATE
`, scope, key).Scan(
			&rowScope,
			&rowKey,
			&rowRequestHash,
			&rowOwnerToken,
			&rowStatus,
			&rowResponseJSON,
			&rowExpiresAt,
			&rowCreatedAt,
		)
		if err != nil {
			return err
		}

		record := idempotency.Key{
			Scope:       rowScope,
			Key:         rowKey,
			RequestHash: scanNullString(rowRequestHash),
			Status:      rowStatus,
			ResponseJSON: func() []byte {
				if len(rowResponseJSON) == 0 {
					return nil
				}
				return rowResponseJSON
			}(),
			ExpiresAt: rowExpiresAt,
		}
		if rowCreatedAt.Valid {
			record.CreatedAt = rowCreatedAt.Time
		}

		if record.ExpiresAt.Before(now) {
			_, err := tx.ExecContext(ctx, `
UPDATE idempotency_keys
SET request_hash = ?, owner_token = ?, status = 'started', response_json = NULL, expires_at = ?, created_at = CURRENT_TIMESTAMP
WHERE scope = ? AND idempotency_key = ?
`,
				sql.NullString{String: requestHash, Valid: stringsTrimNotEmpty(requestHash)},
				ownerToken,
				expiresAt,
				scope,
				key,
			)
			if err != nil {
				return err
			}

			out.Result = portsid.AcquireResultAcquired
			out.Record = idempotency.Key{
				Scope:       scope,
				Key:         key,
				RequestHash: requestHash,
				Status:      "started",
				ExpiresAt:   expiresAt,
				CreatedAt:   now,
			}
			return nil
		}

		if requestHash != "" && record.RequestHash != "" && record.RequestHash != requestHash {
			out.Result = portsid.AcquireResultHashMismatch
			out.Record = record
			return nil
		}

		if record.Status == "completed" {
			out.Result = portsid.AcquireResultAlreadyCompleted
			out.Record = record
			return nil
		}

		if record.Status == "failed" {
			out.Result = portsid.AcquireResultAlreadyCompleted
			out.Record = record
			return nil
		}

		out.Result = portsid.AcquireResultAlreadyInProgress
		out.Record = record
		return nil
	})
	if err != nil {
		return portsid.AcquireOutput{}, err
	}
	return out, nil
}

func (r *Repository) Complete(ctx context.Context, scope, key, ownerToken string, responseJSON any) (bool, error) {
	b, err := json.Marshal(responseJSON)
	if err != nil {
		return false, err
	}
	res, err := r.db.ExecContext(ctx, `
UPDATE idempotency_keys
SET status='completed', response_json = ?
WHERE scope = ? AND idempotency_key = ?
  AND status = 'started'
  AND (owner_token = ? OR owner_token IS NULL)
`, json.RawMessage(b), scope, key, ownerToken)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) Fail(ctx context.Context, scope, key, ownerToken, errorMessage string) (bool, error) {
	payload := map[string]any{"error_message": errorMessage}
	b, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	res, err := r.db.ExecContext(ctx, `
UPDATE idempotency_keys
SET status='failed', response_json = ?
WHERE scope = ? AND idempotency_key = ?
  AND status = 'started'
  AND (owner_token = ? OR owner_token IS NULL)
`, json.RawMessage(b), scope, key, ownerToken)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) Release(ctx context.Context, scope, key, ownerToken, errorMessage string) (bool, error) {
	payload := map[string]any{"error_message": errorMessage}
	b, err := json.Marshal(payload)
	if err != nil {
		return false, err
	}
	expiredAt := time.Now().UTC().Add(-time.Second)
	res, err := r.db.ExecContext(ctx, `
UPDATE idempotency_keys
SET status='failed', response_json = ?, expires_at = ?
WHERE scope = ? AND idempotency_key = ?
  AND status = 'started'
  AND (owner_token = ? OR owner_token IS NULL)
`, json.RawMessage(b), expiredAt, scope, key, ownerToken)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func scanNullString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func stringsTrimNotEmpty(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\n' && s[i] != '\r' {
			return true
		}
	}
	return false
}

var _ portsid.KeyRepository = (*Repository)(nil)
