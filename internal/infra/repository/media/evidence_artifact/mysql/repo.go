package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("media_evidence_artifact")}
}

func (r *Repository) Create(ctx context.Context, p portsmedia.EvidenceArtifactCreateParams) (domainmedia.EvidenceArtifact, error) {
	table, err := tableForKind(p.Kind)
	if err != nil {
		return domainmedia.EvidenceArtifact{}, err
	}

	res, err := r.db.ExecContext(ctx, fmt.Sprintf(`
INSERT INTO %s (
  asset_kind, asset_id, dvr_id, camera_id, user_id, status, status_message,
  file_name, file_path, content_type, file_size, snapshot_at_seconds,
  clip_start_seconds, clip_end_seconds
) VALUES (
  ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)`, table),
		p.AssetKind,
		p.AssetID,
		p.DvrID,
		p.CameraID,
		p.UserID,
		p.Status,
		p.StatusMessage,
		p.FileName,
		p.FilePath,
		p.ContentType,
		p.FileSize,
		nullFloat64(p.SnapshotAtSeconds, p.Kind == "snapshot" || p.Kind == "export"),
		nullFloat64(p.ClipStartSeconds, p.Kind == "clip" || p.Kind == "export"),
		nullFloat64(p.ClipEndSeconds, p.Kind == "clip" || p.Kind == "export"),
	)
	if err != nil {
		if mysqldb.IsDuplicateKeyErr(err) {
			return domainmedia.EvidenceArtifact{}, portscommon.ErrConflict
		}
		return domainmedia.EvidenceArtifact{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domainmedia.EvidenceArtifact{}, err
	}

	return r.getByID(ctx, p.Kind, uint64(id))
}

func (r *Repository) Get(ctx context.Context, kind string, id uint64) (domainmedia.EvidenceArtifact, error) {
	return r.getByID(ctx, kind, id)
}

func (r *Repository) List(ctx context.Context, filter portsmedia.EvidenceArtifactListFilter, p portscommon.Pagination) ([]domainmedia.EvidenceArtifact, uint64, error) {
	page := portscommon.NormalizePage(p.Page)
	perPage := portscommon.NormalizePerPage(p.PerPage)
	offset := (page - 1) * perPage

	unionSQL := evidenceUnionSQL()
	whereSQL, args := buildEvidenceFilters(filter)

	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM (%s) evidence%s`, unionSQL, whereSQL)
	var total uint64
	if err := r.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
SELECT
  id, kind, asset_kind, asset_id, dvr_id, camera_id, user_id, status, status_message,
  file_name, file_path, content_type, file_size, snapshot_at_seconds, clip_start_seconds,
  clip_end_seconds, created_at, updated_at
FROM (%s) evidence
%s
ORDER BY %s
LIMIT ? OFFSET ?
`, unionSQL, whereSQL, buildEvidenceOrder(p.Sort, p.Order))
	args = append(args, perPage, offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domainmedia.EvidenceArtifact, 0)
	for rows.Next() {
		item, scanErr := scanEvidenceArtifactList(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) getByID(ctx context.Context, kind string, id uint64) (domainmedia.EvidenceArtifact, error) {
	table, err := tableForKind(kind)
	if err != nil {
		return domainmedia.EvidenceArtifact{}, err
	}

	row := r.db.QueryRowContext(ctx, fmt.Sprintf(`
SELECT
  id, asset_kind, asset_id, dvr_id, camera_id, user_id, status, status_message,
  file_name, file_path, content_type, file_size, snapshot_at_seconds,
  clip_start_seconds, clip_end_seconds, created_at, updated_at
FROM %s
WHERE id = ?
`, table), id)

	return scanEvidenceArtifact(kind, row)
}

func tableForKind(kind string) (string, error) {
	switch kind {
	case "snapshot":
		return "media_snapshots", nil
	case "clip":
		return "media_clips", nil
	case "export":
		return "media_exports", nil
	default:
		return "", fmt.Errorf("unsupported evidence kind: %s", kind)
	}
}

func evidenceUnionSQL() string {
	return `
SELECT id, 'snapshot' AS kind, asset_kind, asset_id, dvr_id, camera_id, user_id, status, status_message, file_name, file_path, content_type, file_size, snapshot_at_seconds, clip_start_seconds, clip_end_seconds, created_at, updated_at
FROM media_snapshots
UNION ALL
SELECT id, 'clip' AS kind, asset_kind, asset_id, dvr_id, camera_id, user_id, status, status_message, file_name, file_path, content_type, file_size, snapshot_at_seconds, clip_start_seconds, clip_end_seconds, created_at, updated_at
FROM media_clips
UNION ALL
SELECT id, 'export' AS kind, asset_kind, asset_id, dvr_id, camera_id, user_id, status, status_message, file_name, file_path, content_type, file_size, snapshot_at_seconds, clip_start_seconds, clip_end_seconds, created_at, updated_at
FROM media_exports`
}

func buildEvidenceFilters(filter portsmedia.EvidenceArtifactListFilter) (string, []any) {
	conditions := make([]string, 0, 7)
	args := make([]any, 0, 7)

	if kind := strings.ToLower(strings.TrimSpace(filter.Kind)); kind != "" {
		conditions = append(conditions, "kind = ?")
		args = append(args, kind)
	}
	if assetKind := strings.ToLower(strings.TrimSpace(filter.AssetKind)); assetKind != "" {
		conditions = append(conditions, "asset_kind = ?")
		args = append(args, assetKind)
	}
	if filter.DvrID != 0 {
		conditions = append(conditions, "dvr_id = ?")
		args = append(args, filter.DvrID)
	}
	if filter.CameraID != 0 {
		conditions = append(conditions, "camera_id = ?")
		args = append(args, filter.CameraID)
	}
	if filter.UserID != 0 {
		conditions = append(conditions, "user_id = ?")
		args = append(args, filter.UserID)
	}
	if status := strings.ToLower(strings.TrimSpace(filter.Status)); status != "" {
		conditions = append(conditions, "status = ?")
		args = append(args, status)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		conditions = append(conditions, "(file_name LIKE ? OR status_message LIKE ?)")
		args = append(args, "%"+query+"%", "%"+query+"%")
	}

	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func buildEvidenceOrder(sort, order string) string {
	column := "created_at"
	switch strings.TrimSpace(sort) {
	case "id":
		column = "id"
	case "kind":
		column = "kind"
	case "asset_kind":
		column = "asset_kind"
	case "asset_id":
		column = "asset_id"
	case "status":
		column = "status"
	case "updated_at":
		column = "updated_at"
	case "created_at":
		column = "created_at"
	}

	direction := "DESC"
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		direction = "ASC"
	}
	return fmt.Sprintf("%s %s, id %s", column, direction, direction)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEvidenceArtifact(kind string, row rowScanner) (domainmedia.EvidenceArtifact, error) {
	var (
		item              domainmedia.EvidenceArtifact
		snapshotAtSeconds sql.NullFloat64
		clipStartSeconds  sql.NullFloat64
		clipEndSeconds    sql.NullFloat64
	)

	item.Kind = kind
	if err := row.Scan(
		&item.ID,
		&item.AssetKind,
		&item.AssetID,
		&item.DvrID,
		&item.CameraID,
		&item.UserID,
		&item.Status,
		&item.StatusMessage,
		&item.FileName,
		&item.FilePath,
		&item.ContentType,
		&item.FileSize,
		&snapshotAtSeconds,
		&clipStartSeconds,
		&clipEndSeconds,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.EvidenceArtifact{}, portscommon.ErrNotFound
		}
		return domainmedia.EvidenceArtifact{}, err
	}

	if snapshotAtSeconds.Valid {
		item.SnapshotAtSeconds = snapshotAtSeconds.Float64
	}
	if clipStartSeconds.Valid {
		item.ClipStartSeconds = clipStartSeconds.Float64
	}
	if clipEndSeconds.Valid {
		item.ClipEndSeconds = clipEndSeconds.Float64
	}
	return item, nil
}

func scanEvidenceArtifactList(row rowScanner) (domainmedia.EvidenceArtifact, error) {
	var (
		item              domainmedia.EvidenceArtifact
		snapshotAtSeconds sql.NullFloat64
		clipStartSeconds  sql.NullFloat64
		clipEndSeconds    sql.NullFloat64
	)
	if err := row.Scan(
		&item.ID,
		&item.Kind,
		&item.AssetKind,
		&item.AssetID,
		&item.DvrID,
		&item.CameraID,
		&item.UserID,
		&item.Status,
		&item.StatusMessage,
		&item.FileName,
		&item.FilePath,
		&item.ContentType,
		&item.FileSize,
		&snapshotAtSeconds,
		&clipStartSeconds,
		&clipEndSeconds,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.EvidenceArtifact{}, portscommon.ErrNotFound
		}
		return domainmedia.EvidenceArtifact{}, err
	}
	if snapshotAtSeconds.Valid {
		item.SnapshotAtSeconds = snapshotAtSeconds.Float64
	}
	if clipStartSeconds.Valid {
		item.ClipStartSeconds = clipStartSeconds.Float64
	}
	if clipEndSeconds.Valid {
		item.ClipEndSeconds = clipEndSeconds.Float64
	}
	return item, nil
}

func nullFloat64(value float64, valid bool) sql.NullFloat64 {
	if !valid {
		return sql.NullFloat64{}
	}
	return sql.NullFloat64{Float64: value, Valid: true}
}
