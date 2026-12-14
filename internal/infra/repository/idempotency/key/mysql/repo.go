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
		// Take the exclusive lock in the original insert. A duplicate INSERT
		// followed by FOR UPDATE would upgrade a shared lock and can deadlock.
		// LAST_INSERT_ID(0) distinguishes a duplicate even with CLIENT_FOUND_ROWS.
		insert, err := tx.ExecContext(ctx, `
INSERT INTO idempotency_keys (scope, idempotency_key, request_hash, owner_token, status, expires_at)
VALUES (?, ?, ?, ?, 'started', ?)
ON DUPLICATE KEY UPDATE id = id + LAST_INSERT_ID(0)
`,
			scope,
			key,
			sql.NullString{String: requestHash, Valid: stringsTrimNotEmpty(requestHash)},
			ownerToken,
			expiresAt,
		)
		if err != nil {
			return err
		}
		insertID, err := insert.LastInsertId()
		if err != nil {
			return err
		}
		if insertID != 0 {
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

		var (
			rowScope              string
			rowKey                string
			rowRequestHash        sql.NullString
			rowOwnerToken         sql.NullString
			rowStatus             string
			rowResponseJSON       []byte
			rowExpiresAt          time.Time
			rowCreatedAt          sql.NullTime
			rowExecutionStartedAt sql.NullTime
		)

		err = tx.QueryRowContext(ctx, `
SELECT scope, idempotency_key, request_hash, owner_token, status, response_json, expires_at, created_at, execution_started_at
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
			&rowExecutionStartedAt,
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

		now := time.Now().UTC()
		expired := !record.ExpiresAt.After(now)
		if expired && !rowExecutionStartedAt.Valid {
			expiresAt := now.Add(time.Duration(ttlSeconds) * time.Second)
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

		if expired {
			out.Result = portsid.AcquireResultOutcomeUnknown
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

func (r *Repository) BeginExecution(ctx context.Context, scope, key, ownerToken string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
UPDATE idempotency_keys
SET execution_started_at = UTC_TIMESTAMP(6)
WHERE `+ownedStartedExecution+`
  AND execution_started_at IS NULL AND expires_at > CURRENT_TIMESTAMP
`, scope, key, ownerToken)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

const ownedStartedExecution = `scope = ? AND idempotency_key = ?
  AND status = 'started' AND owner_token = ?`

// RecordSecretIssuance commits a status-only receipt in the effect's transaction.
func RecordSecretIssuance(ctx context.Context, tx *mysqldb.Tx, execution idempotency.ExecutionRef, status int) error {
	response, err := json.Marshal(map[string]any{
		"__http_status":                        status,
		"__http_body_empty":                    true,
		idempotency.ServiceAccountSecretIssued: true,
	})
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `
UPDATE idempotency_keys
SET status = 'completed', response_json = ?, execution_started_at = NULL
WHERE `+ownedStartedExecution+` AND execution_started_at IS NOT NULL
`, json.RawMessage(response), execution.Scope, execution.Key, execution.OwnerToken)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return idempotency.ErrExecutionNotOwned
	}
	return nil
}

func (r *Repository) Complete(ctx context.Context, scope, key, ownerToken string, responseJSON any, outcomeUnknown bool) (bool, error) {
	b, err := json.Marshal(responseJSON)
	if err != nil {
		return false, err
	}
	res, err := r.db.ExecContext(ctx, `
UPDATE idempotency_keys
SET status='completed', response_json = ?, execution_started_at = IF(?, execution_started_at, NULL)
WHERE scope = ? AND idempotency_key = ?
  AND status = 'started'
  AND (owner_token = ? OR owner_token IS NULL)
`, json.RawMessage(b), outcomeUnknown, scope, key, ownerToken)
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
  AND status = 'started' AND execution_started_at IS NULL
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
  AND status = 'started' AND execution_started_at IS NULL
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
