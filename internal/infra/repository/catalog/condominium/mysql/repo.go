package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("catalog_condominium")}
}

func (r *Repository) List(ctx context.Context, filter portscatalog.CondominiumListFilter, p portscommon.Pagination) ([]catalog.Condominium, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	total, err := r.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	sortCol := "id"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "id":
		sortCol = "id"
	case "name":
		sortCol = "name"
	case "status":
		sortCol = "status"
	case "created_at":
		sortCol = "created_at"
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "id" {
		orderBy += ", id ASC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT id, name, address, status, created_at, updated_at
FROM condominiums
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ? OR address COLLATE utf8mb4_unicode_ci LIKE ?))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy), status, status, query, queryLike, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]catalog.Condominium, 0)
	for rows.Next() {
		item, err := scanCondominium(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

func (r *Repository) Count(ctx context.Context, filter portscatalog.CondominiumListFilter) (uint64, error) {
	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM condominiums
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ? OR address COLLATE utf8mb4_unicode_ci LIKE ?))
`, status, status, query, queryLike, queryLike).Scan(&totalI64)
	if err != nil {
		return 0, err
	}
	return uint64(totalI64), nil
}

func (r *Repository) Get(ctx context.Context, condominiumID uint64) (catalog.Condominium, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT id, name, address, status, created_at, updated_at
FROM condominiums
WHERE id = ?
`, condominiumID)

	item, err := scanCondominium(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.Condominium{}, portscommon.ErrNotFound
		}
		return catalog.Condominium{}, err
	}
	return item, nil
}

func (r *Repository) Create(ctx context.Context, p portscatalog.CondominiumCreateParams) (catalog.Condominium, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO condominiums (name, address, status)
VALUES (?, ?, ?)
`,
		p.Name,
		sql.NullString{String: p.Address, Valid: strings.TrimSpace(p.Address) != ""},
		p.Status,
	)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return catalog.Condominium{}, portscommon.ErrConflict
		}
		return catalog.Condominium{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return catalog.Condominium{}, err
	}
	return r.Get(ctx, uint64(id))
}

func (r *Repository) Update(ctx context.Context, condominiumID uint64, patch portscatalog.CondominiumUpdatePatch) (catalog.Condominium, error) {
	set := make([]string, 0, 4)
	args := make([]any, 0, 8)

	if patch.Name != nil {
		set = append(set, "name = ?")
		args = append(args, derefString(patch.Name))
	}
	if patch.Address != nil {
		value := strings.TrimSpace(derefString(patch.Address))
		if value == "" {
			set = append(set, "address = NULL")
		} else {
			set = append(set, "address = ?")
			args = append(args, value)
		}
	}
	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, derefString(patch.Status))
	}

	if len(set) == 0 {
		return r.Get(ctx, condominiumID)
	}

	args = append(args, condominiumID)
	res, err := r.db.ExecContext(ctx, "UPDATE condominiums SET "+strings.Join(set, ", ")+" WHERE id = ?", args...)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return catalog.Condominium{}, portscommon.ErrConflict
		}
		return catalog.Condominium{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return catalog.Condominium{}, err
	}
	if affected == 0 {
		return catalog.Condominium{}, portscommon.ErrNotFound
	}
	return r.Get(ctx, condominiumID)
}

func (r *Repository) Delete(ctx context.Context, condominiumID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM condominiums WHERE id = ?`, condominiumID)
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

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCondominium(r rowScanner) (catalog.Condominium, error) {
	var (
		id                   uint64
		name                 string
		address, status      sql.NullString
		createdAt, updatedAt sql.NullTime
	)

	if err := r.Scan(&id, &name, &address, &status, &createdAt, &updatedAt); err != nil {
		return catalog.Condominium{}, err
	}

	out := catalog.Condominium{
		ID:      id,
		Name:    name,
		Address: scanNullString(address),
	}
	if status.Valid {
		out.Status = status.String
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = updatedAt.Time
	}
	out.Normalize()
	return out, nil
}

var _ portscatalog.CondominiumRepository = (*Repository)(nil)
