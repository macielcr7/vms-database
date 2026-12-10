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
	return &Repository{db: db.WithRepository("iam_permission")}
}

func (r *Repository) List(ctx context.Context, filter portsiam.PermissionListFilter, p portscommon.Pagination) ([]iam.Permission, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM permissions
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (permission COLLATE utf8mb4_unicode_ci LIKE ?))
`, status, status, query, queryLike).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT id, permission, description, status, created_at
FROM permissions
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (permission COLLATE utf8mb4_unicode_ci LIKE ?))
ORDER BY id ASC
LIMIT ? OFFSET ?
`, status, status, query, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]iam.Permission, 0)
	for rows.Next() {
		item, err := scanPermission(rows)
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

func (r *Repository) Get(ctx context.Context, permissionID uint64) (iam.Permission, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, permission, description, status, created_at
FROM permissions
WHERE id = ?
`, permissionID)

	item, err := scanPermission(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.Permission{}, portscommon.ErrNotFound
		}
		return iam.Permission{}, err
	}
	return item, nil
}

func (r *Repository) Create(ctx context.Context, p portsiam.PermissionCreateParams) (iam.Permission, error) {
	if strings.TrimSpace(p.Status) == "" {
		p.Status = "active"
	}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO permissions (permission, description, status)
VALUES (?, ?, ?)
`,
		p.Permission,
		sql.NullString{String: p.Description, Valid: strings.TrimSpace(p.Description) != ""},
		p.Status,
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.Permission{}, portscommon.ErrConflict
		}
		return iam.Permission{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return iam.Permission{}, err
	}
	return r.Get(ctx, uint64(id))
}

func (r *Repository) Update(ctx context.Context, permissionID uint64, patch portsiam.PermissionUpdatePatch) (iam.Permission, error) {
	set := make([]string, 0, 3)
	args := make([]any, 0, 6)

	if patch.Permission != nil {
		set = append(set, "permission = ?")
		args = append(args, derefString(patch.Permission))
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

	if len(set) == 0 {
		return r.Get(ctx, permissionID)
	}

	args = append(args, permissionID)
	res, err := r.db.ExecContext(ctx, "UPDATE permissions SET "+strings.Join(set, ", ")+" WHERE id = ?", args...)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.Permission{}, portscommon.ErrConflict
		}
		return iam.Permission{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return iam.Permission{}, err
	}
	if affected == 0 {
		return iam.Permission{}, portscommon.ErrNotFound
	}
	return r.Get(ctx, permissionID)
}

func (r *Repository) Delete(ctx context.Context, permissionID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM permissions WHERE id = ?`, permissionID)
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

func scanPermission(r rowScanner) (iam.Permission, error) {
	var (
		id          uint64
		permission  string
		description sql.NullString
		status      sql.NullString
		createdAt   sql.NullTime
	)

	err := r.Scan(&id, &permission, &description, &status, &createdAt)
	if err != nil {
		return iam.Permission{}, err
	}

	out := iam.Permission{
		ID:          id,
		Permission:  permission,
		Description: scanNullString(description),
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

var _ portsiam.PermissionRepository = (*Repository)(nil)
