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
	// Lock the camera before taking any consistent read. Two operators (including
	// clients of the existing period endpoint) must observe the same reservation.
	var id uint64
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var eligible bool
		err := tx.QueryRowContext(ctx, `SELECT c.status='active' AND c.recording_enabled AND d.status='active'
FROM cameras c JOIN dvrs d ON d.id=c.dvr_id
WHERE c.id=? AND d.id=? AND (?=0 OR d.condominium_id=?) FOR UPDATE OF c FOR SHARE OF d`,
			p.CameraID, p.DvrID, p.CondominiumID, p.CondominiumID).Scan(&eligible)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrConflict
		}
		if err != nil {
			return err
		}
		if p.Assisted && !eligible {
			return portscommon.ErrConflict
		}

		err = tx.QueryRowContext(ctx, `SELECT id FROM period_recordings
WHERE camera_id=? AND dvr_id=? AND start_time=? AND end_time=?
 AND (assisted_recovery=1 OR ? OR status IN ('pending','scheduled','processing','completed'))
ORDER BY assisted_recovery DESC, id DESC LIMIT 1`, p.CameraID, p.DvrID, p.StartTime, p.EndTime, p.Assisted).Scan(&id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		var marker any
		if p.Assisted {
			// A catalog refresh can race with confirmation. Never fill a stale gap
			// over another item, even one that has failed or is still converting.
			blocked, err := RecoveryBlocked(ctx, tx, p.CameraID, p.StartTime, p.EndTime, false)
			if err != nil {
				return err
			}
			if blocked {
				return portscommon.ErrConflict
			}
			marker = 1
		} else if err := CheckAutoOverlap(ctx, tx, p.CameraID, p.StartTime, p.EndTime); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO period_recordings
(dvr_id,camera_id,user_id,start_time,end_time,release_at,status,assisted_recovery)
VALUES (?,?,?,?,?,?,'pending',?)`, p.DvrID, p.CameraID, sql.NullInt64{Int64: int64(p.UserID), Valid: p.UserID != 0}, p.StartTime, p.EndTime, p.ReleaseAt, marker)
		if err != nil {
			return err
		}
		inserted, err := res.LastInsertId()
		id = uint64(inserted)
		return err
	})
	if err != nil {
		return media.PeriodRecording{}, err
	}
	return r.Get(ctx, id)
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

	from := `FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
`
	where := `WHERE (? = 0 OR p.dvr_id = ?)
  AND (? = 0 OR p.camera_id = ?)
  AND (? = 0 OR p.user_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR p.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    p.status_message COLLATE utf8mb4_unicode_ci LIKE ?
    OR CAST(p.id AS CHAR) LIKE ?
    OR CAST(COALESCE(p.replay_session_id, 0) AS CHAR) LIKE ?
  ))
`
	args := []any{filter.DvrID, filter.DvrID, filter.CameraID, filter.CameraID, filter.UserID, filter.UserID, filter.CondominiumID, filter.CondominiumID, status, status, query, queryLike, queryLike, queryLike}
	if filter.Window != nil {
		from, to := filter.Window.WholeSecondBounds()
		where += " AND p.start_time < ? AND p.end_time > ?"
		args = append(args, to, from)
	}
	var totalI64 int64
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) "+from+where, args...).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "p.id" {
		orderBy += ", p.id DESC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT`+periodRecordingColumns+from+periodRecordingReplayJoin+where+` ORDER BY %s LIMIT ? OFFSET ?`, orderBy), append(args, limit, offset)...)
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
SELECT`+periodRecordingColumns+`FROM period_recordings p
JOIN dvrs d ON d.id = p.dvr_id
`+periodRecordingReplayJoin+`WHERE p.id = ?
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
	res, err := r.db.ExecContext(ctx, "UPDATE period_recordings SET "+strings.Join(set, ", ")+" WHERE id = ? AND auto_schedule_id IS NULL", args...)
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

const periodRecordingColumns = `
  p.id, p.dvr_id, p.camera_id, p.user_id, p.start_time, p.end_time, p.release_at, p.status, p.status_message,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  p.replay_session_id, p.created_at, p.updated_at,
  r.id, r.dvr_id, r.camera_id, COALESCE(r.status, ''), COALESCE(r.conversion_status, ''),
  COALESCE(r.mp4_file_path, ''), COALESCE(r.mp4_file_size, 0), COALESCE(r.mp4_duration_seconds, 0),
  COALESCE(r.conversion_error, ''), COALESCE(r.original_deleted, 0), COALESCE(r.capture_generation, 0),
  COALESCE(r.period_run_unstarted_for_id, 0),
  EXISTS(SELECT 1 FROM system_alerts a WHERE a.resource_type = 'replay' AND a.resource_id = r.id
    AND a.alert_type IN ('MEDIA_MISSING', 'STORAGE_WARNING') AND a.resolved = 0)
`

const periodRecordingReplayJoin = `LEFT JOIN replay_sessions r
  ON r.id = p.replay_session_id AND r.dvr_id = p.dvr_id AND r.camera_id = p.camera_id
`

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
		replayDBID      sql.NullInt64
		replayDvrID     sql.NullInt64
		replayCameraID  sql.NullInt64
		replayStatus    string
		conversion      string
		mp4FilePath     string
		mp4FileSize     int64
		mp4Duration     float64
		conversionError string
		originalDeleted bool
		captureGen      uint64
		unstartedForID  uint64
		hasOpenAlert    bool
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
		&replayDBID,
		&replayDvrID,
		&replayCameraID,
		&replayStatus,
		&conversion,
		&mp4FilePath,
		&mp4FileSize,
		&mp4Duration,
		&conversionError,
		&originalDeleted,
		&captureGen,
		&unstartedForID,
		&hasOpenAlert,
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
	out.MediaState = media.DerivePeriodRecordingMediaState(out, media.PeriodRecordingMediaEvidence{
		Found:                    replayDBID.Valid,
		DvrID:                    nullInt64Uint64(replayDvrID),
		CameraID:                 nullInt64Uint64(replayCameraID),
		Status:                   replayStatus,
		ConversionStatus:         conversion,
		MP4FilePath:              mp4FilePath,
		MP4FileSize:              mp4FileSize,
		MP4DurationSeconds:       mp4Duration,
		ConversionError:          conversionError,
		OriginalDeleted:          originalDeleted,
		CaptureGeneration:        captureGen,
		PeriodRunUnstartedForID:  unstartedForID,
		HasOpenMediaStorageAlert: hasOpenAlert,
	})
	return out, nil
}

func nullInt64Uint64(value sql.NullInt64) uint64 {
	if !value.Valid || value.Int64 < 0 {
		return 0
	}
	return uint64(value.Int64)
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
