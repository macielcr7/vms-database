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

const externalIdentitySelect = `
SELECT ei.id, ei.identity_provider_id, ei.user_id, ei.external_subject, ei.external_email, ei.external_name,
       ei.last_login_at, ei.created_at, ei.updated_at, ip.provider_key, ip.name, u.email, u.full_name, u.status
`

const externalIdentityFrom = `
FROM external_identities ei
INNER JOIN identity_providers ip ON ip.id = ei.identity_provider_id
INNER JOIN users u ON u.id = ei.user_id
`

const externalIdentityListFrom = externalIdentityFrom + `
INNER JOIN roles r ON r.id = u.role_id
WHERE (? = 0 OR ei.identity_provider_id = ?)
  AND (? = FALSE OR r.delegated_assignable = TRUE)
  AND (? = '' OR (
    ei.external_subject COLLATE utf8mb4_unicode_ci LIKE ?
    OR COALESCE(ei.external_email, '') COLLATE utf8mb4_unicode_ci LIKE ?
    OR u.email COLLATE utf8mb4_unicode_ci LIKE ?
    OR u.full_name COLLATE utf8mb4_unicode_ci LIKE ?
  ))
`

func (r *Repository) List(ctx context.Context, filter portsiam.ExternalIdentityListFilter, p portscommon.Pagination) ([]domainiam.ExternalIdentity, portsiam.ExternalIdentityCounts, error) {
	offset, limit := offsetLimit(p)
	sortCol := "ei.updated_at"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "created_at":
		sortCol = "ei.created_at"
	case "last_login_at":
		sortCol = "ei.last_login_at"
	case "external_subject":
		sortCol = "ei.external_subject"
	case "user_email":
		sortCol = "u.email"
	}
	orderDir := "DESC"
	if strings.EqualFold(strings.TrimSpace(p.Order), "asc") {
		orderDir = "ASC"
	}

	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"
	args := []any{filter.IdentityProviderID, filter.IdentityProviderID, filter.DelegatedAssignableOnly, query, queryLike, queryLike, queryLike, queryLike}

	var counts portsiam.ExternalIdentityCounts
	items := make([]domainiam.ExternalIdentity, 0)
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		err := tx.QueryRowContext(ctx, "SELECT COUNT(*), COUNT(DISTINCT ei.user_id) "+externalIdentityListFrom, args...).Scan(&counts.Total, &counts.UniqueUsers)
		if err != nil {
			return err
		}

		orderBy := fmt.Sprintf("ORDER BY %s %s, ei.id DESC LIMIT ? OFFSET ?", sortCol, orderDir)
		rows, err := tx.QueryContext(ctx, externalIdentitySelect+externalIdentityListFrom+orderBy, append(args, limit, offset)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item, err := scanExternalIdentity(rows)
			if err != nil {
				return err
			}
			items = append(items, item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, portsiam.ExternalIdentityCounts{}, err
	}
	return items, counts, nil
}

func (r *Repository) GetByProviderAndSubject(ctx context.Context, identityProviderID uint64, subject string) (domainiam.ExternalIdentity, error) {
	row := r.db.QueryRowContext(ctx, externalIdentitySelect+externalIdentityFrom+
		"WHERE ei.identity_provider_id = ? AND ei.external_subject = ?", identityProviderID, subject)
	return scanExternalIdentity(row)
}

func (r *Repository) GetByID(ctx context.Context, externalIdentityID uint64) (domainiam.ExternalIdentity, error) {
	return getByID(ctx, r.db, externalIdentityID)
}

func (r *Repository) GetByProviderAndUser(ctx context.Context, identityProviderID, userID uint64) (domainiam.ExternalIdentity, error) {
	row := r.db.QueryRowContext(ctx, externalIdentitySelect+externalIdentityFrom+
		"WHERE ei.identity_provider_id = ? AND ei.user_id = ?", identityProviderID, userID)
	return scanExternalIdentity(row)
}

func (r *Repository) Rebind(ctx context.Context, externalIdentityID, userID, expectedUserID uint64) (domainiam.ExternalIdentity, error) {
	var item domainiam.ExternalIdentity
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := lockActiveUser(ctx, tx, userID); err != nil {
			return err
		}
		currentUserID, err := lockBindingOwner(ctx, tx, externalIdentityID, expectedUserID)
		if err != nil {
			return err
		}
		if currentUserID != userID {
			_, err := tx.ExecContext(ctx, `
UPDATE external_identities SET user_id = ?, updated_at = UTC_TIMESTAMP() WHERE id = ?
`, userID, externalIdentityID)
			if mysqldb.IsDuplicateKeyErr(err) {
				return portscommon.ErrConflict
			}
			if err != nil {
				return err
			}
		}
		item, err = getByID(ctx, tx, externalIdentityID)
		return err
	})
	if err != nil {
		return domainiam.ExternalIdentity{}, err
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, externalIdentityID, expectedUserID uint64) error {
	return mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if _, err := lockBindingOwner(ctx, tx, externalIdentityID, expectedUserID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM external_identities WHERE id = ?`, externalIdentityID)
		return err
	})
}

func lockBindingOwner(ctx context.Context, tx *mysqldb.Tx, externalIdentityID, expectedUserID uint64) (uint64, error) {
	var currentUserID uint64
	err := tx.QueryRowContext(ctx, "SELECT user_id FROM external_identities WHERE id = ? FOR UPDATE", externalIdentityID).Scan(&currentUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, portscommon.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if expectedUserID != 0 && currentUserID != expectedUserID {
		return 0, portscommon.ErrConflict
	}
	return currentUserID, nil
}

func (r *Repository) Upsert(ctx context.Context, p portsiam.ExternalIdentityUpsertParams) (domainiam.ExternalIdentity, error) {
	var item domainiam.ExternalIdentity
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var issuer sql.NullString
		var status domainiam.EntityStatus
		// The issuer may only change while this same provider lock is held.
		err := tx.QueryRowContext(ctx, "SELECT issuer_url, status FROM identity_providers WHERE id = ? FOR UPDATE", p.IdentityProviderID).Scan(&issuer, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrNotFound
		}
		if err != nil {
			return err
		}
		if (p.ExpectedIssuer != "" && issuer.String != p.ExpectedIssuer) || (!p.CreateOnly && status != domainiam.EntityStatusActive) {
			return portscommon.ErrConflict
		}
		if err := lockActiveUser(ctx, tx, p.UserID); err != nil {
			return err
		}

		id, err := saveExternalIdentity(ctx, tx, p)
		if err != nil {
			return err
		}
		item, err = getByID(ctx, tx, id)
		return err
	})
	if err != nil {
		return domainiam.ExternalIdentity{}, err
	}
	return item, nil
}

func lockActiveUser(ctx context.Context, tx *mysqldb.Tx, userID uint64) error {
	var status sql.NullString
	err := tx.QueryRowContext(ctx, "SELECT status FROM users WHERE id = ? FOR SHARE", userID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status.String != string(domainiam.EntityStatusActive) {
		return portscommon.ErrConflict
	}
	return nil
}

func saveExternalIdentity(ctx context.Context, tx *mysqldb.Tx, p portsiam.ExternalIdentityUpsertParams) (uint64, error) {
	if p.ExpectedExternalIdentityID != 0 {
		return p.ExpectedExternalIdentityID, recordLogin(ctx, tx, p.ExpectedExternalIdentityID, p)
	}
	query := `
INSERT INTO external_identities (
  identity_provider_id, user_id, external_subject, external_email, external_name, last_login_at
) VALUES (?, ?, ?, ?, ?, ?)
`
	if p.CreateOnly {
		p.LastLoginAt = time.Time{}
	} else {
		// Duplicate keys may match either uniqueness constraint. Capture the row without changing it.
		query += "ON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id)"
	}
	email := nullString(strings.TrimSpace(p.ExternalEmail))
	name := nullString(strings.TrimSpace(p.ExternalName))
	lastLogin := toNullTime(p.LastLoginAt)
	res, err := tx.ExecContext(ctx, query, p.IdentityProviderID, p.UserID, p.ExternalSubject, email, name, lastLogin)
	if mysqldb.IsDuplicateKeyErr(err) {
		return 0, portscommon.ErrConflict
	}
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil || p.CreateOnly {
		return uint64(id), err
	}

	return uint64(id), recordLogin(ctx, tx, uint64(id), p)
}

func recordLogin(ctx context.Context, tx *mysqldb.Tx, id uint64, p portsiam.ExternalIdentityUpsertParams) error {
	var providerID, userID uint64
	var subject string
	err := tx.QueryRowContext(ctx, "SELECT identity_provider_id, user_id, external_subject FROM external_identities WHERE id = ? FOR UPDATE", id).
		Scan(&providerID, &userID, &subject)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrConflict
	}
	if err != nil {
		return err
	}
	if providerID != p.IdentityProviderID || userID != p.UserID || subject != p.ExternalSubject {
		return portscommon.ErrConflict
	}
	email := nullString(strings.TrimSpace(p.ExternalEmail))
	name := nullString(strings.TrimSpace(p.ExternalName))
	lastLogin := toNullTime(p.LastLoginAt)
	_, err = tx.ExecContext(ctx, `
UPDATE external_identities
SET external_email = ?, external_name = ?, last_login_at = ?
WHERE id = ? AND (last_login_at IS NULL OR last_login_at <= ?)
`, email, name, lastLogin, id, lastLogin)
	return err
}

func getByID(ctx context.Context, db mysqldb.DBTX, externalIdentityID uint64) (domainiam.ExternalIdentity, error) {
	row := db.QueryRowContext(ctx, externalIdentitySelect+externalIdentityFrom+"WHERE ei.id = ?", externalIdentityID)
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
