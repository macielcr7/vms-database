package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/macielcr7/vms-database/internal/domain/entity/iam"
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
	return &Repository{db: db.WithRepository("iam_user")}
}

func (r *Repository) List(ctx context.Context, filter portsiam.UserListFilter, p portscommon.Pagination) ([]iam.User, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "id"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "id":
		sortCol = "users.id"
	case "username":
		sortCol = "users.username"
	case "email":
		sortCol = "users.email"
	case "created_at":
		sortCol = "users.created_at"
	}

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM users
INNER JOIN roles ON roles.id = users.role_id
WHERE (? = 0 OR users.role_id = ?)
  AND (? = 0 OR users.condominium_id = ?)
  AND (? = '' OR users.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR roles.delegated_assignable = TRUE)
  AND (? = '' OR (users.username COLLATE utf8mb4_unicode_ci LIKE ? OR users.email COLLATE utf8mb4_unicode_ci LIKE ?))
`, filter.RoleID, filter.RoleID, filter.CondominiumID, filter.CondominiumID, status, status, filter.DelegatedAssignableOnly, query, queryLike, queryLike).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "id" {
		orderBy += ", id ASC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT users.id, users.username, users.email, users.full_name, users.role_id, COALESCE(users.condominium_id, 0) AS condominium_id, users.department, users.phone, users.avatar_url, users.status,
       users.last_login, users.password_changed_at, users.force_password_change, users.created_at, users.updated_at, users.auth_generation
FROM users
INNER JOIN roles ON roles.id = users.role_id
WHERE (? = 0 OR users.role_id = ?)
  AND (? = 0 OR users.condominium_id = ?)
  AND (? = '' OR users.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR roles.delegated_assignable = TRUE)
  AND (? = '' OR (users.username COLLATE utf8mb4_unicode_ci LIKE ? OR users.email COLLATE utf8mb4_unicode_ci LIKE ?))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy), filter.RoleID, filter.RoleID, filter.CondominiumID, filter.CondominiumID, status, status, filter.DelegatedAssignableOnly, query, queryLike, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]iam.User, 0)
	for rows.Next() {
		item, err := scanUser(rows)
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

func (r *Repository) Get(ctx context.Context, userID uint64) (iam.User, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, username, email, full_name, role_id, COALESCE(condominium_id, 0) AS condominium_id, department, phone, avatar_url, status,
       last_login, password_changed_at, force_password_change, created_at, updated_at, auth_generation
FROM users
WHERE id = ?
`, userID)

	item, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.User{}, portscommon.ErrNotFound
		}
		return iam.User{}, err
	}
	return item, nil
}

func (r *Repository) Create(ctx context.Context, p portsiam.UserCreateParams) (iam.User, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO users (
  username, email, password_hash, full_name, role_id, condominium_id, department, phone, avatar_url, status, force_password_change
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		p.Username,
		p.Email,
		p.PasswordHash,
		p.FullName,
		p.RoleID,
		sql.NullInt64{Int64: int64(p.CondominiumID), Valid: p.CondominiumID != 0},
		sql.NullString{String: p.Department, Valid: strings.TrimSpace(p.Department) != ""},
		sql.NullString{String: p.Phone, Valid: strings.TrimSpace(p.Phone) != ""},
		sql.NullString{String: p.AvatarURL, Valid: strings.TrimSpace(p.AvatarURL) != ""},
		p.Status,
		sql.NullBool{Bool: p.ForcePasswordChange, Valid: true},
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.User{}, portscommon.ErrConflict
		}
		return iam.User{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return iam.User{}, err
	}
	return r.Get(ctx, uint64(id))
}

const activePasswordSession = ` AND status = 'active' AND EXISTS (
  SELECT 1 FROM user_sessions s
  WHERE s.id = ? AND s.user_id = users.id AND s.is_active = TRUE AND s.expires_at > CURRENT_TIMESTAMP
)`

func (r *Repository) GetPasswordHashForSession(ctx context.Context, userID, sessionID uint64) (string, error) {
	var hash string
	err := r.db.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id = ?"+activePasswordSession, userID, sessionID).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", portsiam.ErrSessionAuthorizationChanged
	}
	return hash, err
}

func (r *Repository) Update(ctx context.Context, userID uint64, patch portsiam.UserUpdatePatch) (iam.User, error) {
	set := make([]string, 0, 12)
	args := make([]any, 0, 16)

	if patch.Username != nil {
		set = append(set, "username = ?")
		args = append(args, derefString(patch.Username))
	}
	if patch.Email != nil {
		set = append(set, "email = ?")
		args = append(args, derefString(patch.Email))
	}
	if patch.PasswordHash != nil {
		set = append(set, "password_hash = ?")
		args = append(args, derefString(patch.PasswordHash))
		set = append(set, "password_changed_at = CURRENT_TIMESTAMP")
	}
	if patch.FullName != nil {
		set = append(set, "full_name = ?")
		args = append(args, derefString(patch.FullName))
	}
	if patch.RoleID != nil {
		set = append(set, "role_id = ?")
		args = append(args, derefUint64(patch.RoleID))
	}
	if patch.CondominiumID != nil {
		if *patch.CondominiumID == 0 {
			set = append(set, "condominium_id = NULL")
		} else {
			set = append(set, "condominium_id = ?")
			args = append(args, derefUint64(patch.CondominiumID))
		}
	}
	if patch.Department != nil {
		v := strings.TrimSpace(derefString(patch.Department))
		if v == "" {
			set = append(set, "department = NULL")
		} else {
			set = append(set, "department = ?")
			args = append(args, v)
		}
	}
	if patch.Phone != nil {
		v := strings.TrimSpace(derefString(patch.Phone))
		if v == "" {
			set = append(set, "phone = NULL")
		} else {
			set = append(set, "phone = ?")
			args = append(args, v)
		}
	}
	if patch.AvatarURL != nil {
		v := strings.TrimSpace(derefString(patch.AvatarURL))
		if v == "" {
			set = append(set, "avatar_url = NULL")
		} else {
			set = append(set, "avatar_url = ?")
			args = append(args, v)
		}
	}
	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, derefString(patch.Status))
	}
	if patch.ForcePasswordChange != nil {
		set = append(set, "force_password_change = ?")
		args = append(args, derefBool(patch.ForcePasswordChange))
	}

	invalidateSessions := patch.InvalidateSessions || patch.PasswordHash != nil ||
		(patch.Status != nil && *patch.Status == string(iam.EntityStatusInactive))
	if invalidateSessions {
		set = append(set, "auth_generation = auth_generation + 1")
	}

	if len(set) == 0 {
		return r.Get(ctx, userID)
	}

	execUpdate := func(dbt mysqldb.DBTX) error {
		updateArgs := append(append([]any{}, args...), userID)
		query := "UPDATE users SET " + strings.Join(set, ", ") + " WHERE id = ?"
		// Recheck after hashing. A concurrent reset or logout may have revoked the session.
		if patch.PasswordSessionID != 0 {
			query += activePasswordSession
			updateArgs = append(updateArgs, patch.PasswordSessionID)
		}
		res, err := dbt.ExecContext(ctx, query, updateArgs...)
		if err != nil {
			if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
				return portscommon.ErrConflict
			}
			return err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			if patch.PasswordSessionID != 0 {
				return portsiam.ErrSessionAuthorizationChanged
			}
			return portscommon.ErrNotFound
		}
		if invalidateSessions {
			if _, err := dbt.ExecContext(ctx, `
UPDATE user_sessions
SET is_active = FALSE, updated_at = CURRENT_TIMESTAMP
WHERE user_id = ? AND is_active = TRUE
`, userID); err != nil {
				return err
			}
		}
		return nil
	}

	if invalidateSessions {
		if err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
			return execUpdate(tx)
		}); err != nil {
			if errors.Is(err, portscommon.ErrConflict) {
				return iam.User{}, portscommon.ErrConflict
			}
			if errors.Is(err, portscommon.ErrNotFound) {
				return iam.User{}, portscommon.ErrNotFound
			}
			return iam.User{}, err
		}
	} else {
		if err := execUpdate(r.db); err != nil {
			if errors.Is(err, portscommon.ErrConflict) {
				return iam.User{}, portscommon.ErrConflict
			}
			if errors.Is(err, portscommon.ErrNotFound) {
				return iam.User{}, portscommon.ErrNotFound
			}
			return iam.User{}, err
		}
	}
	return r.Get(ctx, userID)
}

func (r *Repository) Delete(ctx context.Context, userID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, userID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, nil
	}
	return true, nil
}

func (r *Repository) GetAuthByUsernameOrEmail(ctx context.Context, usernameOrEmail string) (iam.UserAuth, error) {
	var (
		id             uint64
		roleID         uint64
		condominiumID  sql.NullInt64
		passwordHash   string
		status         sql.NullString
		forcePwdChange sql.NullBool
		authGeneration uint64
	)

	err := r.db.QueryRowContext(ctx, `
SELECT id, role_id, password_hash, status, force_password_change
     , condominium_id, auth_generation
FROM users
WHERE username = ? OR email = ?
LIMIT 1
`, usernameOrEmail, usernameOrEmail).Scan(&id, &roleID, &passwordHash, &status, &forcePwdChange, &condominiumID, &authGeneration)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.UserAuth{}, portscommon.ErrNotFound
		}
		return iam.UserAuth{}, err
	}

	out := iam.UserAuth{
		ID:             id,
		RoleID:         roleID,
		PasswordHash:   passwordHash,
		AuthGeneration: authGeneration,
	}
	if condominiumID.Valid {
		out.CondominiumID = uint64(condominiumID.Int64)
	}
	if status.Valid {
		out.Status = iam.EntityStatus(status.String)
	}
	if forcePwdChange.Valid {
		out.ForcePasswordChange = forcePwdChange.Bool
	}
	return out, nil
}

func (r *Repository) TouchLastLogin(ctx context.Context, userID uint64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE users SET last_login = CURRENT_TIMESTAMP WHERE id = ?`, userID)
	return err
}

func normalizePagination(p portscommon.Pagination) portscommon.Pagination {
	p.Page = portscommon.NormalizePage(p.Page)
	p.PerPage = portscommon.NormalizePerPage(p.PerPage)
	if strings.TrimSpace(p.Order) == "" {
		p.Order = "asc"
	}
	p.Order = strings.ToLower(p.Order)
	if p.Order != "asc" && p.Order != "desc" {
		p.Order = "asc"
	}
	return p
}

func offsetLimit(p portscommon.Pagination) (offset int, limit int) {
	p = normalizePagination(p)
	return (p.Page - 1) * p.PerPage, p.PerPage
}

func scanNullString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(r rowScanner) (iam.User, error) {
	var (
		id                           uint64
		username, email, fullName    string
		roleID                       uint64
		condominiumID                sql.NullInt64
		department, phone, avatarURL sql.NullString
		status                       sql.NullString
		lastLogin, passwordChangedAt sql.NullTime
		forcePasswordChange          sql.NullBool
		createdAt, updatedAt         sql.NullTime
		authGeneration               uint64
	)

	err := r.Scan(
		&id,
		&username,
		&email,
		&fullName,
		&roleID,
		&condominiumID,
		&department,
		&phone,
		&avatarURL,
		&status,
		&lastLogin,
		&passwordChangedAt,
		&forcePasswordChange,
		&createdAt,
		&updatedAt,
		&authGeneration,
	)
	if err != nil {
		return iam.User{}, err
	}

	out := iam.User{
		ID:             id,
		Username:       username,
		Email:          email,
		FullName:       fullName,
		RoleID:         roleID,
		Department:     scanNullString(department),
		Phone:          scanNullString(phone),
		AvatarURL:      scanNullString(avatarURL),
		AuthGeneration: authGeneration,
	}
	if condominiumID.Valid {
		out.CondominiumID = uint64(condominiumID.Int64)
	}
	if status.Valid {
		out.Status = iam.EntityStatus(status.String)
	}
	if lastLogin.Valid {
		out.LastLogin = lastLogin.Time
	}
	if passwordChangedAt.Valid {
		out.PasswordChangedAt = passwordChangedAt.Time
	}
	if forcePasswordChange.Valid {
		out.ForcePasswordChange = forcePasswordChange.Bool
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = updatedAt.Time
	}
	return out, nil
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefUint64(p *uint64) uint64 {
	if p == nil {
		return 0
	}
	return *p
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

var _ portsiam.UserRepository = (*Repository)(nil)
