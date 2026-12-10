package mysql

import (
	"context"
	"database/sql"
	"errors"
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
	return &Repository{db: db.WithRepository("iam_role")}
}

func (r *Repository) List(ctx context.Context, filter portsiam.RoleListFilter, p portscommon.Pagination) ([]iam.Role, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM roles
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR delegated_assignable = TRUE)
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ?))
`, status, status, filter.DelegatedAssignableOnly, query, queryLike).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT id, name, description, status, delegated_assignable, created_at
FROM roles
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR delegated_assignable = TRUE)
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ?))
ORDER BY id ASC
LIMIT ? OFFSET ?
`, status, status, filter.DelegatedAssignableOnly, query, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]iam.Role, 0)
	for rows.Next() {
		item, err := scanRole(rows)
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

func (r *Repository) Get(ctx context.Context, roleID uint64) (iam.Role, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, name, description, status, delegated_assignable, created_at
FROM roles
WHERE id = ?
`, roleID)

	item, err := scanRole(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.Role{}, portscommon.ErrNotFound
		}
		return iam.Role{}, err
	}
	return item, nil
}

// GetByName looks up a role by its unique name.
func (r *Repository) GetByName(ctx context.Context, name string) (iam.Role, error) {
	item, err := scanRole(r.db.QueryRowContext(ctx, `
SELECT id, name, description, status, delegated_assignable, created_at
FROM roles
WHERE name = ?
`, name))
	if errors.Is(err, sql.ErrNoRows) {
		return iam.Role{}, portscommon.ErrNotFound
	}
	return item, err
}

func (r *Repository) Create(ctx context.Context, p portsiam.RoleCreateParams) (iam.Role, error) {
	if strings.TrimSpace(p.Status) == "" {
		p.Status = "active"
	}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO roles (name, description, status, delegated_assignable)
VALUES (?, ?, ?, ?)
`,
		p.Name,
		sql.NullString{String: p.Description, Valid: strings.TrimSpace(p.Description) != ""},
		p.Status,
		p.DelegatedAssignable,
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.Role{}, portscommon.ErrConflict
		}
		return iam.Role{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return iam.Role{}, err
	}
	return r.Get(ctx, uint64(id))
}

func (r *Repository) Update(ctx context.Context, roleID uint64, patch portsiam.RoleUpdatePatch) (iam.Role, error) {
	set := make([]string, 0, 4)
	args := make([]any, 0, 7)

	if patch.Name != nil {
		set = append(set, "name = ?")
		args = append(args, derefString(patch.Name))
	}
	if patch.Description != nil {
		v := strings.TrimSpace(derefString(patch.Description))
		if v == "" {
			set = append(set, "description = NULL")
		} else {
			set = append(set, "description = ?")
			args = append(args, v)
		}
	}
	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, derefString(patch.Status))
	}
	if patch.DelegatedAssignable != nil {
		set = append(set, "delegated_assignable = ?")
		args = append(args, derefBool(patch.DelegatedAssignable))
	}

	if len(set) == 0 {
		return r.Get(ctx, roleID)
	}

	args = append(args, roleID)
	res, err := r.db.ExecContext(ctx, "UPDATE roles SET "+strings.Join(set, ", ")+" WHERE id = ?", args...)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.Role{}, portscommon.ErrConflict
		}
		return iam.Role{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return iam.Role{}, err
	}
	if affected == 0 {
		return iam.Role{}, portscommon.ErrNotFound
	}
	return r.Get(ctx, roleID)
}

func (r *Repository) Delete(ctx context.Context, roleID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, roleID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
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

func scanRole(r rowScanner) (iam.Role, error) {
	var (
		id                  uint64
		name                string
		description         sql.NullString
		status              sql.NullString
		delegatedAssignable bool
		createdAt           sql.NullTime
	)

	err := r.Scan(&id, &name, &description, &status, &delegatedAssignable, &createdAt)
	if err != nil {
		return iam.Role{}, err
	}

	out := iam.Role{
		ID:                  id,
		Name:                name,
		Description:         scanNullString(description),
		DelegatedAssignable: delegatedAssignable,
	}
	if status.Valid {
		out.Status = iam.EntityStatus(status.String)
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	return out, nil
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

var _ portsiam.RoleRepository = (*Repository)(nil)
