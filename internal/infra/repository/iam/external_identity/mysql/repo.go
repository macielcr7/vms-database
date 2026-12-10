package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("iam_external_identity")}
}

func (r *Repository) List(ctx context.Context, filter portsiam.ExternalIdentityListFilter, p portscommon.Pagination) ([]domainiam.ExternalIdentity, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "ei.updated_at"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "updated_at":
		sortCol = "ei.updated_at"
	case "created_at":
		sortCol = "ei.created_at"
	case "last_login_at":
		sortCol = "ei.last_login_at"
	case "external_subject":
		sortCol = "ei.external_subject"
	case "user_email":
		sortCol = "u.email"
	}

	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM external_identities ei
INNER JOIN identity_providers ip ON ip.id = ei.identity_provider_id
INNER JOIN users u ON u.id = ei.user_id
INNER JOIN roles r ON r.id = u.role_id
WHERE (? = 0 OR ei.identity_provider_id = ?)
  AND (? = FALSE OR r.delegated_assignable = TRUE)
  AND (? = '' OR (
    ei.external_subject COLLATE utf8mb4_unicode_ci LIKE ?
    OR COALESCE(ei.external_email, '') COLLATE utf8mb4_unicode_ci LIKE ?
    OR u.email COLLATE utf8mb4_unicode_ci LIKE ?
    OR u.full_name COLLATE utf8mb4_unicode_ci LIKE ?
  ))
`, filter.IdentityProviderID, filter.IdentityProviderID, filter.DelegatedAssignableOnly, query, queryLike, queryLike, queryLike, queryLike).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s, ei.id DESC", sortCol, orderDir)

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
  ei.id, ei.identity_provider_id, ei.user_id, ei.external_subject, ei.external_email, ei.external_name, ei.last_login_at, ei.created_at, ei.updated_at,
  ip.provider_key, ip.name,
  u.email, u.full_name, u.status
FROM external_identities ei
INNER JOIN identity_providers ip ON ip.id = ei.identity_provider_id
INNER JOIN users u ON u.id = ei.user_id
INNER JOIN roles r ON r.id = u.role_id
WHERE (? = 0 OR ei.identity_provider_id = ?)
  AND (? = FALSE OR r.delegated_assignable = TRUE)
  AND (? = '' OR (
    ei.external_subject COLLATE utf8mb4_unicode_ci LIKE ?
    OR COALESCE(ei.external_email, '') COLLATE utf8mb4_unicode_ci LIKE ?
    OR u.email COLLATE utf8mb4_unicode_ci LIKE ?
    OR u.full_name COLLATE utf8mb4_unicode_ci LIKE ?
  ))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy), filter.IdentityProviderID, filter.IdentityProviderID, filter.DelegatedAssignableOnly, query, queryLike, queryLike, queryLike, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domainiam.ExternalIdentity, 0)
	for rows.Next() {
		item, scanErr := scanExternalIdentity(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, uint64(totalI64), nil
}

func (r *Repository) GetByProviderAndSubject(ctx context.Context, identityProviderID uint64, subject string) (domainiam.ExternalIdentity, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  ei.id, ei.identity_provider_id, ei.user_id, ei.external_subject, ei.external_email, ei.external_name, ei.last_login_at, ei.created_at, ei.updated_at,
  ip.provider_key, ip.name,
  u.email, u.full_name, u.status
FROM external_identities ei
INNER JOIN identity_providers ip ON ip.id = ei.identity_provider_id
INNER JOIN users u ON u.id = ei.user_id
WHERE ei.identity_provider_id = ? AND ei.external_subject = ?
`, identityProviderID, strings.TrimSpace(subject))
	return scanExternalIdentity(row)
}

func (r *Repository) GetByID(ctx context.Context, externalIdentityID uint64) (domainiam.ExternalIdentity, error) {
	return r.getByID(ctx, externalIdentityID)
}

func (r *Repository) GetByProviderAndUser(ctx context.Context, identityProviderID, userID uint64) (domainiam.ExternalIdentity, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  ei.id, ei.identity_provider_id, ei.user_id, ei.external_subject, ei.external_email, ei.external_name, ei.last_login_at, ei.created_at, ei.updated_at,
  ip.provider_key, ip.name,
  u.email, u.full_name, u.status
FROM external_identities ei
INNER JOIN identity_providers ip ON ip.id = ei.identity_provider_id
INNER JOIN users u ON u.id = ei.user_id
WHERE ei.identity_provider_id = ? AND ei.user_id = ?
`, identityProviderID, userID)
	return scanExternalIdentity(row)
}

func (r *Repository) Rebind(ctx context.Context, externalIdentityID, userID uint64) (domainiam.ExternalIdentity, error) {
	res, err := r.db.ExecContext(ctx, `
UPDATE external_identities
SET user_id = ?, updated_at = UTC_TIMESTAMP()
WHERE id = ?
`, userID, externalIdentityID)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return domainiam.ExternalIdentity{}, portscommon.ErrConflict
		}
		return domainiam.ExternalIdentity{}, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return domainiam.ExternalIdentity{}, err
	}
	if rowsAffected == 0 {
		return domainiam.ExternalIdentity{}, portscommon.ErrNotFound
	}
	return r.getByID(ctx, externalIdentityID)
}

func (r *Repository) Delete(ctx context.Context, externalIdentityID uint64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM external_identities WHERE id = ?`, externalIdentityID)
	if err != nil {
		return err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return portscommon.ErrNotFound
	}
	return nil
}

func (r *Repository) Upsert(ctx context.Context, p portsiam.ExternalIdentityUpsertParams) (domainiam.ExternalIdentity, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO external_identities (
  identity_provider_id, user_id, external_subject, external_email, external_name, last_login_at
) VALUES (?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  user_id = VALUES(user_id),
  external_email = VALUES(external_email),
  external_name = VALUES(external_name),
  last_login_at = VALUES(last_login_at),
  updated_at = UTC_TIMESTAMP(),
  id = LAST_INSERT_ID(id)
`,
		p.IdentityProviderID,
		p.UserID,
		strings.TrimSpace(p.ExternalSubject),
		nullString(strings.TrimSpace(p.ExternalEmail)),
		nullString(strings.TrimSpace(p.ExternalName)),
		toNullTime(p.LastLoginAt),
	)
	if err != nil {
		return domainiam.ExternalIdentity{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domainiam.ExternalIdentity{}, err
	}
	return r.getByID(ctx, uint64(id))
}

func (r *Repository) getByID(ctx context.Context, externalIdentityID uint64) (domainiam.ExternalIdentity, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  ei.id, ei.identity_provider_id, ei.user_id, ei.external_subject, ei.external_email, ei.external_name, ei.last_login_at, ei.created_at, ei.updated_at,
  ip.provider_key, ip.name,
  u.email, u.full_name, u.status
FROM external_identities ei
INNER JOIN identity_providers ip ON ip.id = ei.identity_provider_id
INNER JOIN users u ON u.id = ei.user_id
WHERE ei.id = ?
`, externalIdentityID)
	return scanExternalIdentity(row)
}

func scanExternalIdentity(scanner interface{ Scan(dest ...any) error }) (domainiam.ExternalIdentity, error) {
	var (
		item         domainiam.ExternalIdentity
		email        sql.NullString
		fullName     sql.NullString
		lastLogin    sql.NullTime
		providerKey  sql.NullString
		providerName sql.NullString
		userEmail    sql.NullString
		userFullName sql.NullString
		userStatus   sql.NullString
	)

	err := scanner.Scan(
		&item.ID,
		&item.IdentityProviderID,
		&item.UserID,
		&item.ExternalSubject,
		&email,
		&fullName,
		&lastLogin,
		&item.CreatedAt,
		&item.UpdatedAt,
		&providerKey,
		&providerName,
		&userEmail,
		&userFullName,
		&userStatus,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainiam.ExternalIdentity{}, portscommon.ErrNotFound
		}
		return domainiam.ExternalIdentity{}, err
	}

	item.ExternalEmail = nullStringValue(email)
	item.ExternalName = nullStringValue(fullName)
	item.ProviderKey = nullStringValue(providerKey)
	item.ProviderName = nullStringValue(providerName)
	item.UserEmail = nullStringValue(userEmail)
	item.UserFullName = nullStringValue(userFullName)
	item.UserStatus = domainiam.EntityStatus(nullStringValue(userStatus))
	if lastLogin.Valid {
		item.LastLoginAt = lastLogin.Time.UTC()
	}
	item.Normalize()
	return item, nil
}

func nullString(v string) sql.NullString {
	return sql.NullString{String: v, Valid: strings.TrimSpace(v) != ""}
}

func nullStringValue(v sql.NullString) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func toNullTime(v time.Time) sql.NullTime {
	if v.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: v.UTC(), Valid: true}
}

func normalizePagination(p portscommon.Pagination) portscommon.Pagination {
	p.Page = portscommon.NormalizePage(p.Page)
	p.PerPage = portscommon.NormalizePerPage(p.PerPage)
	return p
}

func offsetLimit(p portscommon.Pagination) (offset int, limit int) {
	p = normalizePagination(p)
	page := p.Page
	if page <= 0 {
		page = 1
	}
	offset = (page - 1) * p.PerPage
	limit = p.PerPage
	return offset, limit
}
