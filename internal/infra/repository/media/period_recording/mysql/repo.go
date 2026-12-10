package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/media"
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
	return &Repository{db: db.WithRepository("media_period_recording")}
}

func (r *Repository) Create(ctx context.Context, p portsmedia.PeriodRecordingCreateParams) (media.PeriodRecording, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO period_recordings (
  dvr_id, camera_id, user_id, start_time, end_time, release_at, status
) VALUES (
  ?, ?, ?, ?, ?, ?, 'pending'
)
`,
		p.DvrID,
		p.CameraID,
		sql.NullInt64{Int64: int64(p.UserID), Valid: p.UserID != 0},
		p.StartTime,
		p.EndTime,
		p.ReleaseAt,
	)
	if err != nil {
		return media.PeriodRecording{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return media.PeriodRecording{}, err
	}
	return r.Get(ctx, uint64(id))
}

func (r *Repository) List(ctx context.Context, filter portsmedia.PeriodRecordingListFilter, p portscommon.Pagination) ([]media.PeriodRecording, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "p.release_at"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "release_at":
		sortCol = "p.release_at"
	case "id":
		sortCol = "p.id"
	case "start_time":
		sortCol = "p.start_time"
	case "end_time":
		sortCol = "p.end_time"
	case "status":
		sortCol = "p.status"
	case "created_at":
		sortCol = "p.created_at"
	case "updated_at":
		sortCol = "p.updated_at"
	}

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	var totalI64 int64
	err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
WHERE (? = 0 OR dvr_id = ?)
  AND (? = 0 OR camera_id = ?)
  AND (? = 0 OR user_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR p.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    p.status_message COLLATE utf8mb4_unicode_ci LIKE ?
    OR CAST(p.id AS CHAR) LIKE ?
    OR CAST(COALESCE(p.replay_session_id, 0) AS CHAR) LIKE ?
  ))
`, filter.DvrID, filter.DvrID, filter.CameraID, filter.CameraID, filter.UserID, filter.UserID, filter.CondominiumID, filter.CondominiumID, status, status, query, queryLike, queryLike, queryLike).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "p.id" {
		orderBy += ", p.id DESC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
  p.id, p.dvr_id, p.camera_id, p.user_id, p.start_time, p.end_time, p.release_at, p.status, p.status_message,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  p.replay_session_id, p.created_at, p.updated_at
FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
WHERE (? = 0 OR dvr_id = ?)
  AND (? = 0 OR camera_id = ?)
  AND (? = 0 OR user_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR p.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    p.status_message COLLATE utf8mb4_unicode_ci LIKE ?
    OR CAST(p.id AS CHAR) LIKE ?
    OR CAST(COALESCE(p.replay_session_id, 0) AS CHAR) LIKE ?
  ))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy), filter.DvrID, filter.DvrID, filter.CameraID, filter.CameraID, filter.UserID, filter.UserID, filter.CondominiumID, filter.CondominiumID, status, status, query, queryLike, queryLike, queryLike, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items, err := collectPeriodRecordings(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, uint64(totalI64), nil
}

func (r *Repository) Get(ctx context.Context, periodRecordingID uint64) (media.PeriodRecording, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  p.id, p.dvr_id, p.camera_id, p.user_id, p.start_time, p.end_time, p.release_at, p.status, p.status_message,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  p.replay_session_id, p.created_at, p.updated_at
FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
WHERE p.id = ?
`, periodRecordingID)

	item, err := scanPeriodRecording(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return media.PeriodRecording{}, portscommon.ErrNotFound
		}
		return media.PeriodRecording{}, err
	}
	return item, nil
}

func (r *Repository) UpdateStatus(ctx context.Context, periodRecordingID uint64, patch portsmedia.PeriodRecordingUpdateStatusPatch) (bool, error) {
	set := make([]string, 0, 3)
	args := make([]any, 0, 4)

	if patch.Status != nil {
		set = append(set, "status = ?")
		args = append(args, defaultStringIfEmpty(derefString(patch.Status), "pending"))
	}
	if patch.StatusMessage != nil {
		v := strings.TrimSpace(derefString(patch.StatusMessage))
		if v == "" {
			set = append(set, "status_message = NULL")
		} else {
			set = append(set, "status_message = ?")
			args = append(args, v)
		}
	}
	if patch.ReplaySessionID != nil {
		if derefUint64(patch.ReplaySessionID) == 0 {
			set = append(set, "replay_session_id = NULL")
		} else {
			set = append(set, "replay_session_id = ?")
			args = append(args, derefUint64(patch.ReplaySessionID))
		}
	}

	if len(set) == 0 {
		return false, nil
	}

	args = append(args, periodRecordingID)
	res, err := r.db.ExecContext(ctx, "UPDATE period_recordings SET "+strings.Join(set, ", ")+" WHERE id = ?", args...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanNullString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func scanPeriodRecording(r rowScanner) (media.PeriodRecording, error) {
	var (
		id              uint64
		dvrID           uint64
		cameraID        uint64
		userID          sql.NullInt64
		startTime       time.Time
		endTime         time.Time
		releaseAt       time.Time
		status          string
		statusMessage   sql.NullString
		condominiumID   uint64
		replaySessionID sql.NullInt64
		createdAt       sql.NullTime
		updatedAt       sql.NullTime
	)

	err := r.Scan(
		&id,
		&dvrID,
		&cameraID,
		&userID,
		&startTime,
		&endTime,
		&releaseAt,
		&status,
		&statusMessage,
		&condominiumID,
		&replaySessionID,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return media.PeriodRecording{}, err
	}

	out := media.PeriodRecording{
		ID:            id,
		CondominiumID: condominiumID,
		DvrID:         dvrID,
		CameraID:      cameraID,
		StartTime:     startTime,
		EndTime:       endTime,
		ReleaseAt:     releaseAt,
		Status:        status,
		StatusMessage: scanNullString(statusMessage),
	}
	if userID.Valid {
		out.UserID = uint64(userID.Int64)
	}
	if replaySessionID.Valid {
		out.ReplaySessionID = uint64(replaySessionID.Int64)
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = updatedAt.Time
	}
	return out, nil
}

func collectPeriodRecordings(rows interface {
	Next() bool
	Err() error
	rowScanner
}) ([]media.PeriodRecording, error) {
	items := make([]media.PeriodRecording, 0)
	for rows.Next() {
		item, err := scanPeriodRecording(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func normalizePagination(p portscommon.Pagination) portscommon.Pagination {
	p.Page = portscommon.NormalizePage(p.Page)
	p.PerPage = portscommon.NormalizePerPage(p.PerPage)
	if strings.TrimSpace(p.Order) == "" {
		p.Order = "desc"
	}
	p.Order = strings.ToLower(strings.TrimSpace(p.Order))
	if p.Order != "asc" && p.Order != "desc" {
		p.Order = "desc"
	}
	return p
}

func offsetLimit(p portscommon.Pagination) (offset int, limit int) {
	p = normalizePagination(p)
	return (p.Page - 1) * p.PerPage, p.PerPage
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

func defaultStringIfEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

var _ portsmedia.PeriodRecordingRepository = (*Repository)(nil)
