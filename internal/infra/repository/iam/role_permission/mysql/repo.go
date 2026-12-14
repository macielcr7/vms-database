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
	return &Repository{db: db.WithRepository("iam_role_permission")}
}

func (r *Repository) List(ctx context.Context, filter portsiam.RolePermissionListFilter, p portscommon.Pagination) ([]iam.RolePermission, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM role_permissions
WHERE (? = 0 OR role_id = ?)
  AND (? = 0 OR permission_id = ?)
`, filter.RoleID, filter.RoleID, filter.PermissionID, filter.PermissionID).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT id, role_id, permission_id, granted_by, created_at
FROM role_permissions
WHERE (? = 0 OR role_id = ?)
  AND (? = 0 OR permission_id = ?)
ORDER BY id ASC
LIMIT ? OFFSET ?
`, filter.RoleID, filter.RoleID, filter.PermissionID, filter.PermissionID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]iam.RolePermission, 0)
	for rows.Next() {
		item, err := scanRolePermission(rows)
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

// ListActiveKeys reads a role's active permission keys after the given permission ID.
func (r *Repository) ListActiveKeys(ctx context.Context, roleID, afterPermissionID uint64, limit int) ([]portsiam.ActiveRolePermissionKey, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT rp.permission_id, p.permission
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = ? AND rp.permission_id > ? AND p.status = 'active'
ORDER BY rp.permission_id ASC
LIMIT ?
`, roleID, afterPermissionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var keys []portsiam.ActiveRolePermissionKey
	for rows.Next() {
		var item portsiam.ActiveRolePermissionKey
		if err := rows.Scan(&item.PermissionID, &item.Key); err != nil {
			return nil, err
		}
		keys = append(keys, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return keys, nil
}

func (r *Repository) Get(ctx context.Context, rolePermissionID uint64) (iam.RolePermission, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, role_id, permission_id, granted_by, created_at
FROM role_permissions
WHERE id = ?
`, rolePermissionID)

	item, err := scanRolePermission(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.RolePermission{}, portscommon.ErrNotFound
		}
		return iam.RolePermission{}, err
	}
	return item, nil
}

func (r *Repository) Create(ctx context.Context, p portsiam.RolePermissionCreateParams) (iam.RolePermission, error) {
	_, err := r.db.ExecContext(ctx, `
INSERT INTO role_permissions (role_id, permission_id, granted_by)
VALUES (?, ?, ?)
`, p.RoleID, p.PermissionID, sql.NullInt64{Int64: int64(p.GrantedBy), Valid: p.GrantedBy != 0})
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.RolePermission{}, portscommon.ErrConflict
		}
		return iam.RolePermission{}, err
	}

	row := r.db.QueryRowContext(ctx, `
SELECT id, role_id, permission_id, granted_by, created_at
FROM role_permissions
WHERE role_id = ? AND permission_id = ?
LIMIT 1
`, p.RoleID, p.PermissionID)

	item, err := scanRolePermission(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.RolePermission{}, portscommon.ErrNotFound
		}
		return iam.RolePermission{}, err
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, rolePermissionID uint64, patch portsiam.RolePermissionUpdatePatch) (iam.RolePermission, error) {
	set := make([]string, 0, 3)
	args := make([]any, 0, 6)

	if patch.RoleID != nil {
		set = append(set, "role_id = ?")
		args = append(args, derefUint64(patch.RoleID))
	}
	if patch.PermissionID != nil {
		set = append(set, "permission_id = ?")
		args = append(args, derefUint64(patch.PermissionID))
	}
	if patch.GrantedBy != nil {
		v := derefUint64(patch.GrantedBy)
		if v == 0 {
			set = append(set, "granted_by = NULL")
		} else {
			set = append(set, "granted_by = ?")
			args = append(args, int64(v))
		}
	}

	if len(set) == 0 {
		return r.Get(ctx, rolePermissionID)
	}

	args = append(args, rolePermissionID)
	res, err := r.db.ExecContext(ctx, "UPDATE role_permissions SET "+strings.Join(set, ", ")+" WHERE id = ?", args...)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return iam.RolePermission{}, portscommon.ErrConflict
		}
		return iam.RolePermission{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return iam.RolePermission{}, err
	}
	if affected == 0 {
		return iam.RolePermission{}, portscommon.ErrNotFound
	}
	return r.Get(ctx, rolePermissionID)
}

func (r *Repository) Delete(ctx context.Context, rolePermissionID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM role_permissions WHERE id = ?`, rolePermissionID)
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRolePermission(r rowScanner) (iam.RolePermission, error) {
	var (
		id           uint64
		roleID       uint64
		permissionID uint64
		grantedBy    sql.NullInt64
		createdAt    sql.NullTime
	)

	err := r.Scan(&id, &roleID, &permissionID, &grantedBy, &createdAt)
	if err != nil {
		return iam.RolePermission{}, err
	}

	out := iam.RolePermission{
		ID:           id,
		RoleID:       roleID,
		PermissionID: permissionID,
	}
	if grantedBy.Valid {
		out.GrantedBy = uint64(grantedBy.Int64)
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	return out, nil
}

func derefUint64(p *uint64) uint64 {
	if p == nil {
		return 0
	}
	return *p
}

var _ portsiam.RolePermissionRepository = (*Repository)(nil)
