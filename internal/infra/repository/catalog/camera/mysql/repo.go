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
	return &Repository{db: db.WithRepository("catalog_camera")}
}

func (r *Repository) Get(ctx context.Context, cameraID uint64) (catalog.Camera, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT c.id, c.dvr_id, c.channel, c.name, c.description, c.model, c.stream_type, c.status,
       c.recording_enabled, c.streaming_enabled, c.continuous_stream_enabled, c.created_at, c.updated_at,
       COALESCE(d.condominium_id, 0) AS condominium_id
FROM cameras c
JOIN dvrs d ON d.id = c.dvr_id
WHERE c.id = ?
`, cameraID)

	item, err := scanCamera(row, false)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.Camera{}, portscommon.ErrNotFound
		}
		return catalog.Camera{}, err
	}
	return item, nil
}

func (r *Repository) ListByDvr(ctx context.Context, dvrID uint64) ([]catalog.Camera, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT c.id, c.dvr_id, c.channel, c.name, c.description, c.model, c.stream_type, c.status,
       c.recording_enabled, c.streaming_enabled, c.continuous_stream_enabled, c.created_at, c.updated_at,
       COALESCE(d.condominium_id, 0) AS condominium_id
FROM cameras c
JOIN dvrs d ON d.id = c.dvr_id
WHERE c.dvr_id = ?
ORDER BY c.channel ASC, c.id ASC
`, dvrID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]catalog.Camera, 0)
	for rows.Next() {
		item, err := scanCamera(rows, false)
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

func (r *Repository) List(ctx context.Context, filter portscatalog.CameraListFilter, p portscommon.Pagination) ([]catalog.Camera, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "c.id"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "id":
		sortCol = "c.id"
	case "name":
		sortCol = "c.name"
	case "channel":
		sortCol = "c.channel"
	case "status":
		sortCol = "c.status"
	case "created_at":
		sortCol = "c.created_at"
	}

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"
	channelSet := filter.Channel != nil
	var channel int32
	if filter.Channel != nil {
		channel = int32(*filter.Channel)
	}

	total, err := r.Count(ctx, filter)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "c.id" {
		orderBy += ", c.id ASC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT c.id, c.dvr_id, c.channel, c.name, c.description, c.model, c.stream_type, c.status,
       c.recording_enabled, c.streaming_enabled, c.continuous_stream_enabled, c.created_at, c.updated_at,
       COALESCE(d.condominium_id, 0) AS condominium_id, d.name AS dvr_name
FROM cameras c
JOIN dvrs d ON d.id = c.dvr_id
WHERE (? = 0 OR c.dvr_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR c.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR c.channel = ?)
  AND (? = '' OR (c.name COLLATE utf8mb4_unicode_ci LIKE ?))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy), filter.DvrID, filter.DvrID, filter.CondominiumID, filter.CondominiumID, status, status, channelSet, channel, query, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := make([]catalog.Camera, 0)
	for rows.Next() {
		item, err := scanCamera(rows, true)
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

func (r *Repository) Count(ctx context.Context, filter portscatalog.CameraListFilter) (uint64, error) {
	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"
	channelSet := filter.Channel != nil
	var channel int32
	if filter.Channel != nil {
		channel = int32(*filter.Channel)
	}

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM cameras c
JOIN dvrs d ON d.id = c.dvr_id
WHERE (? = 0 OR c.dvr_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR c.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = FALSE OR c.channel = ?)
  AND (? = '' OR (c.name COLLATE utf8mb4_unicode_ci LIKE ?))
`, filter.DvrID, filter.DvrID, filter.CondominiumID, filter.CondominiumID, status, status, channelSet, channel, query, queryLike).Scan(&totalI64)
	if err != nil {
		return 0, err
	}
	return uint64(totalI64), nil
}

func (r *Repository) Create(ctx context.Context, p portscatalog.CameraCreateParams) (catalog.Camera, error) {
	exists, err := r.dvrExists(ctx, p.DvrID)
	if err != nil {
		return catalog.Camera{}, err
	}
	if !exists {
		return catalog.Camera{}, portscommon.ErrNotFound
	}

	desc := sql.NullString{String: p.Description, Valid: strings.TrimSpace(p.Description) != ""}
	model := sql.NullString{String: p.Model, Valid: strings.TrimSpace(p.Model) != ""}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO cameras (
  dvr_id, channel, name, description, model, stream_type, status,
  recording_enabled, streaming_enabled, continuous_stream_enabled
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		p.DvrID,
		int32(p.Channel),
		p.Name,
		desc,
		model,
		p.StreamType,
		p.Status,
		sql.NullBool{Bool: p.RecordingEnabled, Valid: true},
		sql.NullBool{Bool: p.StreamingEnabled, Valid: true},
		sql.NullBool{Bool: p.ContinuousStreamEnabled, Valid: true},
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return catalog.Camera{}, portscommon.ErrConflict
		}
		return catalog.Camera{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return catalog.Camera{}, err
	}
	return r.Get(ctx, uint64(id))
}

func (r *Repository) Update(ctx context.Context, cameraID uint64, patch portscatalog.CameraUpdatePatch) (catalog.Camera, error) {
	set := make([]string, 0, 10)
	args := make([]any, 0, 14)

	if patch.DvrID != nil {
		set = append(set, "dvr_id = ?")
		args = append(args, derefUint64(patch.DvrID))
	}
	if patch.Channel != nil {
		set = append(set, "channel = ?")
		args = append(args, int32(derefInt(patch.Channel)))
	}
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
	if patch.Model != nil {
		v := strings.TrimSpace(derefString(patch.Model))
		if v == "" {
			set = append(set, "model = NULL")
		} else {
			set = append(set, "model = ?")
			args = append(args, v)
		}
	}
	if patch.StreamType != nil {
		set = append(set, "stream_type = ?")
		args = append(args, derefString(patch.StreamType))
	}
	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, derefString(patch.Status))
	}
	if patch.RecordingEnabled != nil {
		set = append(set, "recording_enabled = ?")
		args = append(args, derefBool(patch.RecordingEnabled))
	}
	if patch.StreamingEnabled != nil {
		set = append(set, "streaming_enabled = ?")
		args = append(args, derefBool(patch.StreamingEnabled))
	}
	if patch.ContinuousStreamEnabled != nil {
		set = append(set, "continuous_stream_enabled = ?")
		args = append(args, derefBool(patch.ContinuousStreamEnabled))
	}

	if len(set) == 0 {
		return r.Get(ctx, cameraID)
	}

	args = append(args, cameraID)
	query := "UPDATE cameras SET " + strings.Join(set, ", ") + " WHERE id = ?"
	if patch.DvrID != nil {
		// Moving a single channel must not transfer its old video history.
		// Lock both memberships through the write, including unassigned DVRs.
		query += ` AND EXISTS (
 SELECT 1 FROM dvrs src JOIN dvrs dst ON dst.id=?
 WHERE src.id=cameras.dvr_id AND src.condominium_id <=> dst.condominium_id FOR SHARE
)`
		args = append(args, *patch.DvrID)
	}
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return catalog.Camera{}, portscommon.ErrConflict
		}
		return catalog.Camera{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return catalog.Camera{}, err
	}
	if affected == 0 {
		current, getErr := r.Get(ctx, cameraID)
		if getErr != nil {
			if errors.Is(getErr, portscommon.ErrNotFound) {
				return catalog.Camera{}, portscommon.ErrNotFound
			}
			return catalog.Camera{}, getErr
		}
		if patch.DvrID != nil && current.DvrID != *patch.DvrID {
			return catalog.Camera{}, portscommon.ErrForbidden
		}
		return current, nil
	}
	return r.Get(ctx, cameraID)
}

func (r *Repository) Delete(ctx context.Context, cameraID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM cameras WHERE id = ?`, cameraID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) dvrExists(ctx context.Context, dvrID uint64) (bool, error) {
	var id uint64
	err := r.db.QueryRowContext(ctx, `SELECT id FROM dvrs WHERE id = ?`, dvrID).Scan(&id)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return true, nil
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCamera(r rowScanner, withDvrName bool) (catalog.Camera, error) {
	var (
		id, dvrID, condominiumID                                    uint64
		channel                                                     int32
		name                                                        string
		dvrName                                                     sql.NullString
		description, model                                          sql.NullString
		streamType, status                                          sql.NullString
		recordingEnabled, streamingEnabled, continuousStreamEnabled sql.NullBool
		createdAt, updatedAt                                        sql.NullTime
	)

	dest := []any{
		&id,
		&dvrID,
		&channel,
		&name,
		&description,
		&model,
		&streamType,
		&status,
		&recordingEnabled,
		&streamingEnabled,
		&continuousStreamEnabled,
		&createdAt,
		&updatedAt,
		&condominiumID,
	}
	if withDvrName {
		dest = append(dest, &dvrName)
	}
	err := r.Scan(dest...)
	if err != nil {
		return catalog.Camera{}, err
	}

	out := catalog.Camera{
		ID:            id,
		DvrID:         dvrID,
		DvrName:       scanNullString(dvrName),
		CondominiumID: condominiumID,
		Channel:       int(channel),
		Name:          name,
		Description:   scanNullString(description),
		Model:         scanNullString(model),
	}
	if streamType.Valid {
		out.StreamType = streamType.String
	}
	if status.Valid {
		out.Status = status.String
	}
	if recordingEnabled.Valid {
		out.RecordingEnabled = recordingEnabled.Bool
	}
	if streamingEnabled.Valid {
		out.StreamingEnabled = streamingEnabled.Bool
	}
	if continuousStreamEnabled.Valid {
		out.ContinuousStreamEnabled = continuousStreamEnabled.Bool
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = updatedAt.Time
	}
	return out, nil
}

var _ portscatalog.CameraRepository = (*Repository)(nil)
