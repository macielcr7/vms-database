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

const (
	manufacturerAliasIntelbras         = "intelbras"
	manufacturerAliasDahuaIntelbras    = "dahua/intelbras"
	manufacturerAliasDahuaIntelbrasAlt = "dahua-intelbras"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("catalog_dvr")}
}

func (r *Repository) ListActive(ctx context.Context) ([]catalog.Dvr, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT id, name, description, ip_address, port, username, password, manufacturer,
       model, firmware_version, serial_number, status, max_channels, created_at, updated_at, condominium_id
FROM dvrs
WHERE status = 'active'
ORDER BY id ASC
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]catalog.Dvr, 0)
	for rows.Next() {
		item, err := scanDvr(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, dvrID uint64) (catalog.Dvr, error) {
	return getDvr(ctx, r.db, dvrID)
}

func getDvr(ctx context.Context, db mysqldb.DBTX, dvrID uint64) (catalog.Dvr, error) {
	row := db.QueryRowContext(ctx, `
SELECT id, name, description, ip_address, port, username, password, manufacturer,
       model, firmware_version, serial_number, status, max_channels, created_at, updated_at, condominium_id
FROM dvrs
WHERE id = ?
`, dvrID)

	item, err := scanDvr(row, false)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.Dvr{}, portscommon.ErrNotFound
		}
		return catalog.Dvr{}, err
	}
	return item, nil
}

func (r *Repository) List(ctx context.Context, filter portscatalog.DvrListFilter, p portscommon.Pagination) ([]catalog.Dvr, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "id"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "id":
		sortCol = "id"
	case "name":
		sortCol = "name"
	case "ip_address":
		sortCol = "ip_address"
	case "status":
		sortCol = "status"
	case "created_at":
		sortCol = "created_at"
	}

	status := strings.TrimSpace(filter.Status)
	manufacturer := catalog.NormalizeDvrManufacturer(filter.Manufacturer)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"
	manufacturerClause, manufacturerArgs := buildManufacturerFilterClause(manufacturer)

	total, err := r.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("d.%s %s", sortCol, orderDir)
	if sortCol != "id" {
		orderBy += ", d.id ASC"
	}

	args := []any{status, status, filter.CondominiumID, filter.CondominiumID, query, queryLike, queryLike}
	args = append(args, manufacturerArgs...)
	args = append(args, limit, offset)

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT d.id, d.name, d.description, d.ip_address, d.port, d.username, d.password, d.manufacturer,
       d.model, d.firmware_version, d.serial_number, d.status, d.max_channels, d.created_at, d.updated_at, d.condominium_id,
       condo.name
FROM dvrs d
LEFT JOIN condominiums condo ON condo.id = d.condominium_id
WHERE (? = '' OR d.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR (d.name COLLATE utf8mb4_unicode_ci LIKE ? OR d.ip_address COLLATE utf8mb4_unicode_ci LIKE ?))
%s
ORDER BY %s
LIMIT ? OFFSET ?
`, manufacturerClause, orderBy), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]catalog.Dvr, 0)
	for rows.Next() {
		item, err := scanDvr(rows, true)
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

func (r *Repository) Count(ctx context.Context, filter portscatalog.DvrListFilter) (uint64, error) {
	status := strings.TrimSpace(filter.Status)
	manufacturer := catalog.NormalizeDvrManufacturer(filter.Manufacturer)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"
	manufacturerClause, manufacturerArgs := buildManufacturerFilterClause(manufacturer)

	var totalI64 int64
	args := []any{status, status, filter.CondominiumID, filter.CondominiumID, query, queryLike, queryLike}
	args = append(args, manufacturerArgs...)

	err := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT COUNT(*)
FROM dvrs
WHERE (? = '' OR status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = 0 OR condominium_id = ?)
  AND (? = '' OR (name COLLATE utf8mb4_unicode_ci LIKE ? OR ip_address COLLATE utf8mb4_unicode_ci LIKE ?))
%s
`, manufacturerClause), args...).Scan(&totalI64)
	if err != nil {
		return 0, err
	}
	return uint64(totalI64), nil
}

func (r *Repository) Create(ctx context.Context, p portscatalog.DvrCreateParams) (catalog.Dvr, error) {
	desc := sql.NullString{String: p.Description, Valid: strings.TrimSpace(p.Description) != ""}
	pass := sql.NullString{String: p.Password, Valid: strings.TrimSpace(p.Password) != ""}
	model := sql.NullString{String: p.Model, Valid: strings.TrimSpace(p.Model) != ""}
	firmware := sql.NullString{String: p.FirmwareVersion, Valid: strings.TrimSpace(p.FirmwareVersion) != ""}
	serial := sql.NullString{String: p.SerialNumber, Valid: strings.TrimSpace(p.SerialNumber) != ""}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO dvrs (
  name, description, ip_address, port, username, password, manufacturer,
  model, firmware_version, serial_number, status, max_channels, condominium_id
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		p.Name,
		desc,
		p.IPAddress,
		sql.NullInt32{Int32: int32(p.Port), Valid: true},
		p.Username,
		pass,
		p.Manufacturer,
		model,
		firmware,
		serial,
		p.Status,
		sql.NullInt32{Int32: int32(p.MaxChannels), Valid: true},
		sql.NullInt64{Int64: int64(p.CondominiumID), Valid: p.CondominiumID != 0},
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return catalog.Dvr{}, portscommon.ErrConflict
		}
		return catalog.Dvr{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return catalog.Dvr{}, err
	}
	return r.Get(ctx, uint64(id))
}

func (r *Repository) Update(ctx context.Context, dvrID uint64, patch portscatalog.DvrUpdatePatch) (catalog.Dvr, error) {
	set := make([]string, 0, 12)
	args := make([]any, 0, 16)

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
	if patch.ClearCondominium {
		set = append(set, "condominium_id = NULL")
	} else if patch.CondominiumID != nil {
		set = append(set, "condominium_id = ?")
		args = append(args, *patch.CondominiumID)
	}
	if patch.IPAddress != nil {
		set = append(set, "ip_address = ?")
		args = append(args, derefString(patch.IPAddress))
	}
	if patch.Port != nil {
		set = append(set, "port = ?")
		args = append(args, derefInt(patch.Port))
	}
	if patch.Username != nil {
		set = append(set, "username = ?")
		args = append(args, derefString(patch.Username))
	}
	if patch.Password != nil {
		v := strings.TrimSpace(derefString(patch.Password))
		if v == "" {
			set = append(set, "password = NULL")
		} else {
			set = append(set, "password = ?")
			args = append(args, v)
		}
	}
	if patch.Manufacturer != nil {
		set = append(set, "manufacturer = ?")
		args = append(args, derefString(patch.Manufacturer))
	}
	if patch.Model != nil {
		v := strings.TrimSpace(derefString(patch.Model))
		if v == "" {
			set = append(set, "model = NULL")
		} else {
			set = append(set, "model = ?")
			args = append(args, v)
		}
	}
	if patch.FirmwareVersion != nil {
		v := strings.TrimSpace(derefString(patch.FirmwareVersion))
		if v == "" {
			set = append(set, "firmware_version = NULL")
		} else {
			set = append(set, "firmware_version = ?")
			args = append(args, v)
		}
	}
	if patch.SerialNumber != nil {
		v := strings.TrimSpace(derefString(patch.SerialNumber))
		if v == "" {
			set = append(set, "serial_number = NULL")
		} else {
			set = append(set, "serial_number = ?")
			args = append(args, v)
		}
	}
	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, derefString(patch.Status))
	}
	if patch.MaxChannels != nil {
		set = append(set, "max_channels = ?")
		args = append(args, derefInt(patch.MaxChannels))
	}

	var updated catalog.Dvr
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := guardDvrUpdate(ctx, tx, dvrID, patch); err != nil {
			return err
		}
		if len(set) > 0 {
			_, err := tx.ExecContext(ctx, "UPDATE dvrs SET "+strings.Join(set, ", ")+" WHERE id = ?", append(args, dvrID)...)
			if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
				return portscommon.ErrConflict
			}
			if err != nil {
				return err
			}
		}
		// MySQL reports zero affected rows for an idempotent update too.
		var err error
		updated, err = getDvr(ctx, tx, dvrID)
		return err
	})
	return updated, err
}

func (r *Repository) Delete(ctx context.Context, dvrID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM dvrs WHERE id = ?`, dvrID)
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

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDvr(r rowScanner, withCondominiumName bool) (catalog.Dvr, error) {
	var (
		id                                             uint64
		name, ipAddress, username, manufacturer        string
		description, password, model, firmware, serial sql.NullString
		port, maxChannels                              sql.NullInt32
		condominiumID                                  sql.NullInt64
		condominiumName                                sql.NullString
		status                                         sql.NullString
		createdAt, updatedAt                           sql.NullTime
	)

	dest := []any{
		&id,
		&name,
		&description,
		&ipAddress,
		&port,
		&username,
		&password,
		&manufacturer,
		&model,
		&firmware,
		&serial,
		&status,
		&maxChannels,
		&createdAt,
		&updatedAt,
		&condominiumID,
	}
	if withCondominiumName {
		dest = append(dest, &condominiumName)
	}
	err := r.Scan(dest...)
	if err != nil {
		return catalog.Dvr{}, err
	}

	out := catalog.Dvr{
		ID:              id,
		Name:            name,
		Description:     scanNullString(description),
		CondominiumName: scanNullString(condominiumName),
		IPAddress:       ipAddress,
		Username:        username,
		Manufacturer:    manufacturer,
		Model:           scanNullString(model),
		Password:        scanNullString(password),
		FirmwareVersion: scanNullString(firmware),
		SerialNumber:    scanNullString(serial),
	}
	if port.Valid {
		out.Port = int(port.Int32)
	}
	if status.Valid {
		out.Status = status.String
	}
	if maxChannels.Valid {
		out.MaxChannels = int(maxChannels.Int32)
	}
	if condominiumID.Valid {
		out.CondominiumID = uint64(condominiumID.Int64)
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

func buildManufacturerFilterClause(manufacturer string) (string, []any) {
	values := manufacturerFilterValues(manufacturer)
	if len(values) == 0 {
		return "", nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", ")
	args := make([]any, 0, len(values))
	for _, value := range values {
		args = append(args, value)
	}

	return fmt.Sprintf("  AND manufacturer COLLATE utf8mb4_unicode_ci IN (%s)\n", placeholders), args
}

func manufacturerFilterValues(manufacturer string) []string {
	switch catalog.NormalizeDvrManufacturer(manufacturer) {
	case "":
		return nil
	case catalog.DvrManufacturerDahua:
		return []string{
			catalog.DvrManufacturerDahua,
			manufacturerAliasIntelbras,
			manufacturerAliasDahuaIntelbras,
			manufacturerAliasDahuaIntelbrasAlt,
		}
	case catalog.DvrManufacturerHikvision:
		return []string{catalog.DvrManufacturerHikvision}
	default:
		return []string{catalog.NormalizeDvrManufacturer(manufacturer)}
	}
}

var _ portscatalog.DvrRepository = (*Repository)(nil)
