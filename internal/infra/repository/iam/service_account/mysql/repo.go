package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/macielcr7/vms-database/internal/domain/entity/iam"
	"github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	idempotencymysql "github.com/macielcr7/vms-database/internal/infra/repository/idempotency/key/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("iam_service_account")}
}

func (r *Repository) List(ctx context.Context, filter portsiam.ServiceAccountListFilter, p portscommon.Pagination) ([]iam.ServiceAccount, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "id"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "id":
		sortCol = "id"
	case "name":
		sortCol = "name"
	case "client_id":
		sortCol = "client_id"
	case "created_at":
		sortCol = "created_at"
	case "updated_at":
		sortCol = "updated_at"
	case "last_used_at":
		sortCol = "last_used_at"
	}

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM service_accounts
INNER JOIN roles ON roles.id = service_accounts.role_id
WHERE (? = 0 OR role_id = ?)
  AND (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR roles.delegated_assignable = TRUE)
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ? OR client_id COLLATE utf8mb4_unicode_ci LIKE ?))
`, filter.RoleID, filter.RoleID, status, status, filter.DelegatedAssignableOnly, query, queryLike, queryLike).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "id" {
		orderBy += ", id ASC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, client_id, name, description, role_id, status, last_used_at, created_at, updated_at, client_secret_hash
FROM service_accounts
INNER JOIN roles ON roles.id = service_accounts.role_id
WHERE (? = 0 OR role_id = ?)
  AND (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR roles.delegated_assignable = TRUE)
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ? OR client_id COLLATE utf8mb4_unicode_ci LIKE ?))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy), filter.RoleID, filter.RoleID, status, status, filter.DelegatedAssignableOnly, query, queryLike, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]iam.ServiceAccount, 0)
	for rows.Next() {
		item, err := scanServiceAccount(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, uint64(totalI64), nil
}

func (r *Repository) Get(ctx context.Context, serviceAccountID uint64) (iam.ServiceAccount, error) {
	return getServiceAccount(ctx, r.db, serviceAccountID)
}

type serviceAccountStore interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) mysqldb.RowScanner
}

func getServiceAccount(ctx context.Context, db serviceAccountStore, serviceAccountID uint64) (iam.ServiceAccount, error) {
	row := db.QueryRowContext(ctx, `
SELECT id, client_id, name, description, role_id, status, last_used_at, created_at, updated_at, client_secret_hash
FROM service_accounts
WHERE id = ?
`, serviceAccountID)

	item, err := scanServiceAccount(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.ServiceAccount{}, portscommon.ErrNotFound
		}
		return iam.ServiceAccount{}, err
	}
	return item, nil
}

func (r *Repository) Create(ctx context.Context, p portsiam.ServiceAccountCreateParams) (iam.ServiceAccount, error) {
	return r.withSecretIssuance(ctx, p.SecretIssuance, http.StatusCreated, func(db serviceAccountStore) (iam.ServiceAccount, error) {
		return createServiceAccount(ctx, db, p)
	})
}

func createServiceAccount(ctx context.Context, db serviceAccountStore, p portsiam.ServiceAccountCreateParams) (iam.ServiceAccount, error) {
	res, err := db.ExecContext(ctx, `
INSERT INTO service_accounts (
  client_id, client_secret_hash, name, description, role_id, status
) VALUES (?, ?, ?, ?, ?, ?)
`,
		p.ClientID,
		p.ClientSecretHash,
		p.Name,
		nullString(p.Description),
		p.RoleID,
		p.Status,
	)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return iam.ServiceAccount{}, portscommon.ErrConflict
		}
		return iam.ServiceAccount{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return iam.ServiceAccount{}, err
	}
	return getServiceAccount(ctx, db, uint64(id))
}

func (r *Repository) Update(ctx context.Context, serviceAccountID uint64, patch portsiam.ServiceAccountUpdatePatch) (iam.ServiceAccount, error) {
	return r.withSecretIssuance(ctx, patch.SecretIssuance, http.StatusOK, func(db serviceAccountStore) (iam.ServiceAccount, error) {
		return updateServiceAccount(ctx, db, serviceAccountID, patch)
	})
}

func updateServiceAccount(ctx context.Context, db serviceAccountStore, serviceAccountID uint64, patch portsiam.ServiceAccountUpdatePatch) (iam.ServiceAccount, error) {
	set := make([]string, 0, 6)
	args := make([]any, 0, 8)

	if patch.ClientSecretHash != nil {
		set = append(set, "client_secret_hash = ?")
		args = append(args, strings.TrimSpace(*patch.ClientSecretHash))
	}
	if patch.Name != nil {
		set = append(set, "name = ?")
		args = append(args, strings.TrimSpace(*patch.Name))
	}
	if patch.Description != nil {
		value := strings.TrimSpace(*patch.Description)
		if value == "" {
			set = append(set, "description = NULL")
		} else {
			set = append(set, "description = ?")
			args = append(args, value)
		}
	}
	if patch.RoleID != nil {
		set = append(set, "role_id = ?")
		args = append(args, *patch.RoleID)
	}
	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, strings.TrimSpace(*patch.Status))
	}
	if len(set) == 0 {
		return getServiceAccount(ctx, db, serviceAccountID)
	}

	res, err := db.ExecContext(ctx, "UPDATE service_accounts SET "+strings.Join(set, ", ")+", updated_at = UTC_TIMESTAMP() WHERE id = ?", append(args, serviceAccountID)...)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return iam.ServiceAccount{}, portscommon.ErrConflict
		}
		return iam.ServiceAccount{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return iam.ServiceAccount{}, err
	}
	if affected == 0 {
		return iam.ServiceAccount{}, portscommon.ErrNotFound
	}
	return getServiceAccount(ctx, db, serviceAccountID)
}

func (r *Repository) withSecretIssuance(ctx context.Context, execution *idempotency.ExecutionRef, status int, mutate func(serviceAccountStore) (iam.ServiceAccount, error)) (iam.ServiceAccount, error) {
	if execution == nil {
		return mutate(r.db)
	}
	var item iam.ServiceAccount
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := idempotencymysql.RecordSecretIssuance(ctx, tx, *execution, status); err != nil {
			return err
		}
		var err error
		item, err = mutate(tx)
		return err
	})
	if err != nil {
		return iam.ServiceAccount{}, err
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, serviceAccountID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM service_accounts WHERE id = ?`, serviceAccountID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) GetAuthByClientID(ctx context.Context, clientID string) (iam.ServiceAccountAuth, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, client_id, client_secret_hash, role_id, status
FROM service_accounts
WHERE client_id = ?
`, strings.TrimSpace(clientID))

	var item iam.ServiceAccountAuth
	var statusValue string
	err := row.Scan(
		&item.ID,
		&item.ClientID,
		&item.ClientSecretHash,
		&item.RoleID,
		&statusValue,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.ServiceAccountAuth{}, portscommon.ErrNotFound
		}
		return iam.ServiceAccountAuth{}, err
	}
	item.Status = iam.EntityStatus(statusValue)
	return item, nil
}

func (r *Repository) TouchLastUsed(ctx context.Context, serviceAccountID uint64) error {
	_, err := r.db.ExecContext(ctx, `
UPDATE service_accounts
SET last_used_at = UTC_TIMESTAMP(), updated_at = updated_at
WHERE id = ?
`, serviceAccountID)
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanServiceAccount(row scanner) (iam.ServiceAccount, error) {
	var item iam.ServiceAccount
	var description sql.NullString
	var lastUsedAt sql.NullTime
	var statusValue string
	var clientSecretHash sql.NullString
	err := row.Scan(
		&item.ID,
		&item.ClientID,
		&item.Name,
		&description,
		&item.RoleID,
		&statusValue,
		&lastUsedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
		&clientSecretHash,
	)
	if err != nil {
		return iam.ServiceAccount{}, err
	}
	item.Description = description.String
	item.Status = iam.EntityStatus(statusValue)
	if lastUsedAt.Valid {
		item.LastUsedAt = lastUsedAt.Time.UTC()
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	item.HasClientSecret = strings.TrimSpace(clientSecretHash.String) != ""
	return item, nil
}

func nullString(value string) sql.NullString {
	value = strings.TrimSpace(value)
	return sql.NullString{String: value, Valid: value != ""}
}

func normalizePagination(p portscommon.Pagination) portscommon.Pagination {
	if p.Page <= 0 {
		p.Page = 1
	}
	if p.PerPage <= 0 {
		p.PerPage = 20
	}
	if p.PerPage > 200 {
		p.PerPage = 200
	}
	p.Sort = strings.TrimSpace(p.Sort)
	order := strings.ToUpper(strings.TrimSpace(p.Order))
	if order != "DESC" {
		order = "ASC"
	}
	p.Order = order
	p.Query = strings.TrimSpace(p.Query)
	return p
}

func offsetLimit(p portscommon.Pagination) (offset, limit int) {
	limit = p.PerPage
	offset = (p.Page - 1) * p.PerPage
	return offset, limit
}
