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
	maintenancemysql "github.com/macielcr7/vms-database/internal/infra/repository/media/maintenance/mysql"
	periodmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("media_replay_session")}
}

func (r *Repository) Create(ctx context.Context, p portsmedia.ReplaySessionCreateParams) (media.ReplaySession, error) {
	var replayID uint64
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := periodmysql.LockAndCheckAuto(ctx, tx, p.CameraID, p.StartTime, p.EndTime); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
INSERT INTO replay_sessions (
  camera_id, dvr_id, user_id, start_time, end_time, status, file_name, file_path, file_size, conversion_status
) VALUES (
  ?, ?, ?, ?, ?, 'pending', ?, ?, 0, 'pending'
)
`,
			p.CameraID,
			p.DvrID,
			sql.NullInt64{Int64: int64(p.UserID), Valid: p.UserID != 0},
			p.StartTime,
			p.EndTime,
			sql.NullString{String: p.FileName, Valid: strings.TrimSpace(p.FileName) != ""},
			sql.NullString{String: p.FilePath, Valid: strings.TrimSpace(p.FilePath) != ""},
		)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		replayID = uint64(id)

		if p.FileName == "" || p.FilePath == "" {
			var createdAtDB time.Time
			if err := tx.QueryRowContext(ctx, `SELECT created_at FROM replay_sessions WHERE id = ?`, replayID).Scan(&createdAtDB); err != nil {
				return err
			}
			if createdAtDB.IsZero() {
				return fmt.Errorf("replay created_at lookup returned zero value for id %d", replayID)
			}
			createdAt := createdAtDB.UTC()

			fileName := fmt.Sprintf("replay_%d.dav", replayID)
			filePath := fmt.Sprintf("replays/%04d/%02d/%02d/%s", createdAt.Year(), createdAt.Month(), createdAt.Day(), fileName)
			if _, err := tx.ExecContext(ctx, `
UPDATE replay_sessions
SET file_name = ?, file_path = ?
WHERE id = ?
`, sql.NullString{String: fileName, Valid: true}, sql.NullString{String: filePath, Valid: true}, replayID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return media.ReplaySession{}, err
	}

	return r.Get(ctx, replayID)
}

func (r *Repository) List(ctx context.Context, filter portsmedia.ReplaySessionListFilter, p portscommon.Pagination) ([]media.ReplaySession, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	sortCol := "r.start_time"
	switch strings.ToLower(strings.TrimSpace(p.Sort)) {
	case "", "start_time":
		sortCol = "r.start_time"
	case "id":
		sortCol = "r.id"
	case "end_time":
		sortCol = "r.end_time"
	case "status":
		sortCol = "r.status"
	case "created_at":
		sortCol = "r.created_at"
	case "updated_at":
		sortCol = "r.updated_at"
	}

	status := strings.TrimSpace(filter.Status)
	query := strings.TrimSpace(filter.Query)
	queryLike := "%" + query + "%"

	// Count and page must use exactly the same scope and interval.
	selection := `
FROM replay_sessions r
JOIN dvrs d ON d.id = r.dvr_id
WHERE (? = 0 OR r.dvr_id = ?)
  AND (? = 0 OR r.camera_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR r.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    r.file_name COLLATE utf8mb4_unicode_ci LIKE ?
    OR r.file_path COLLATE utf8mb4_unicode_ci LIKE ?
    OR r.conversion_error COLLATE utf8mb4_unicode_ci LIKE ?
  ))
`
	args := []any{
		filter.DvrID, filter.DvrID, filter.CameraID, filter.CameraID, filter.CondominiumID, filter.CondominiumID,
		status, status, query, queryLike, queryLike, queryLike,
	}
	if w := filter.Window; w != nil {
		selection += ` AND r.start_time < ? AND (r.end_time > ? OR (r.end_time IS NULL AND r.status IN ('pending', 'downloading')))`
		from, to := w.WholeSecondBounds()
		args = append(args, to, from)
	}
	var totalI64 int64
	err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) "+selection, args...).Scan(&totalI64)
	if err != nil {
		return nil, 0, err
	}

	orderDir := strings.ToUpper(p.Order)
	orderBy := fmt.Sprintf("%s %s", sortCol, orderDir)
	if sortCol != "r.id" {
		orderBy += ", r.id DESC"
	}

	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
  r.id, r.dvr_id, r.camera_id, r.user_id, r.start_time, r.end_time, r.status, r.file_name, r.file_path, r.file_size,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  r.conversion_status, r.conversion_generation, r.mp4_file_name, r.mp4_file_path, r.mp4_file_size, r.mp4_duration_seconds,
  r.conversion_started_at, r.conversion_completed_at, r.conversion_error, r.original_deleted, r.created_at, r.updated_at, r.source_frame_rate, r.capture_generation
%s
ORDER BY %s
LIMIT ? OFFSET ?
`, selection, orderBy), append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items, err := collectReplaySessions(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, uint64(totalI64), nil
}

func (r *Repository) Get(ctx context.Context, replayID uint64) (media.ReplaySession, error) {
	return getReplaySession(ctx, r.db, replayID)
}

func getReplaySession(ctx context.Context, db mysqldb.DBTX, replayID uint64) (media.ReplaySession, error) {
	row := db.QueryRowContext(ctx, `
SELECT
  r.id, r.dvr_id, r.camera_id, r.user_id, r.start_time, r.end_time, r.status, r.file_name, r.file_path, r.file_size,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  r.conversion_status, r.conversion_generation, r.mp4_file_name, r.mp4_file_path, r.mp4_file_size, r.mp4_duration_seconds,
  r.conversion_started_at, r.conversion_completed_at, r.conversion_error, r.original_deleted, r.created_at, r.updated_at, r.source_frame_rate, r.capture_generation
FROM replay_sessions r
JOIN dvrs d ON d.id = r.dvr_id
WHERE r.id = ?
`, replayID)

	item, err := scanReplaySession(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return media.ReplaySession{}, portscommon.ErrNotFound
		}
		return media.ReplaySession{}, err
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, replayID uint64, patch portsmedia.ReplaySessionUpdatePatch) (bool, error) {
	set := make([]string, 0, 11)
	args := make([]any, 0, 14)
	conditions := []string{"id = ?", "retention_attempt = 0"}
	conditionArgs := make([]any, 0, 3)
	hasExpectation := false

	if patch.FileSize != nil {
		set = append(set, "file_size = ?")
		args = append(args, int64(derefUint64(patch.FileSize)))
	}
	if patch.SourceFrameRate != nil {
		set = append(set, "source_frame_rate = ?")
		args = append(args, *patch.SourceFrameRate)
	}
	if patch.Status != nil {
		status := defaultStringIfEmpty(derefString(patch.Status), "pending")
		set = append(set, "status = ?")
		args = append(args, status)
		if status == "downloading" {
			conditions = append(conditions, "(status IS NULL OR status IN ('pending', 'downloading'))")
		}
		if status == "failed" {
			conditions = append(conditions, "(status IS NULL OR status IN ('pending', 'downloading', 'failed'))")
		}
		if status == "completed" {
			conditions = append(conditions, "(status IS NULL OR status IN ('pending', 'downloading'))")
		}
		if status == "pending" {
			// Recovery must reserve a generation before resetting capture state.
			conditions = append(conditions, "1 = 0")
			hasExpectation = true
		}
	}
	if patch.Status != nil || patch.FileSize != nil || patch.SourceFrameRate != nil {
		conditions = append(conditions, "capture_generation = 0")
	}
	if patch.ConversionStatus != nil {
		switch *patch.ConversionStatus {
		case "queued":
			set = append(set, "conversion_generation = conversion_generation + CASE WHEN conversion_status IN ('failed', 'skipped') THEN 1 ELSE 0 END", "conversion_reconcile_at = NULL")
			if patch.ExpectedConversionStatus == nil || patch.ExpectedConversionGeneration == nil {
				conditions = append(conditions, "conversion_status IN ('pending', 'queued')")
			} else {
				conditions = append(conditions, "conversion_status IN ('pending', 'queued', 'failed', 'skipped')")
			}
			hasExpectation = true
		case "pending":
			conditions = append(conditions, "conversion_status = 'pending'")
			hasExpectation = true
		case "converting":
			set = append(set, "conversion_generation = conversion_generation + 1",
				"conversion_lease_expires_at = "+maintenancemysql.ConversionLeaseExpiresAtSQL, "conversion_reconcile_at = NULL")
			conditions = append(conditions, "status = 'completed'", "conversion_status IN ('pending', 'queued', 'converting')",
				"(conversion_status <> 'converting' OR "+maintenancemysql.EffectiveConversionLeaseSQL+" <= CURRENT_TIMESTAMP(6))")
			hasExpectation = true
		case "completed", "failed":
			set = append(set, "conversion_lease_expires_at = NULL")
			conditions = append(conditions, "conversion_status = 'converting'", maintenancemysql.EffectiveConversionLeaseSQL+" > CURRENT_TIMESTAMP(6)")
			hasExpectation = true
		case "skipped":
			conditions = append(conditions, "conversion_status IN ('pending', 'queued')")
			hasExpectation = true
		}
		if (*patch.ConversionStatus == "converting" || *patch.ConversionStatus == "completed" || *patch.ConversionStatus == "failed" || *patch.ConversionStatus == "skipped") && (patch.ExpectedConversionStatus == nil || patch.ExpectedConversionGeneration == nil) {
			conditions = append(conditions, "1 = 0")
		}
		set = append(set, "conversion_status = ?")
		args = append(args, defaultStringIfEmpty(derefString(patch.ConversionStatus), "pending"))
	}
	if patch.Mp4FileName != nil {
		v := strings.TrimSpace(derefString(patch.Mp4FileName))
		if v == "" {
			set = append(set, "mp4_file_name = NULL")
		} else {
			set = append(set, "mp4_file_name = ?")
			args = append(args, v)
		}
	}
	if patch.Mp4FilePath != nil {
		v := strings.TrimSpace(derefString(patch.Mp4FilePath))
		if v == "" {
			set = append(set, "mp4_file_path = NULL")
		} else {
			set = append(set, "mp4_file_path = ?")
			args = append(args, v)
		}
	}
	if patch.Mp4FileSize != nil {
		set = append(set, "mp4_file_size = ?")
		args = append(args, int64(derefUint64(patch.Mp4FileSize)))
	}
	if patch.Mp4DurationSeconds != nil {
		set = append(set, "mp4_duration_seconds = ?")
		args = append(args, float64(derefFloat32(patch.Mp4DurationSeconds)))
	}
	if patch.ConversionStartedAt != nil {
		set = append(set, "conversion_started_at = ?")
		args = append(args, derefTime(patch.ConversionStartedAt))
	}
	if patch.ConversionCompletedAt != nil {
		set = append(set, "conversion_completed_at = ?")
		args = append(args, derefTime(patch.ConversionCompletedAt))
	}
	if patch.ConversionError != nil {
		v := strings.TrimSpace(derefString(patch.ConversionError))
		if v == "" {
			set = append(set, "conversion_error = NULL")
		} else {
			set = append(set, "conversion_error = ?")
			args = append(args, v)
		}
	}
	if patch.OriginalDeleted != nil {
		set = append(set, "original_deleted = ?")
		args = append(args, derefBool(patch.OriginalDeleted))
	}
	if patch.Mp4FileName != nil || patch.Mp4FilePath != nil || patch.Mp4FileSize != nil || patch.Mp4DurationSeconds != nil || patch.ConversionStartedAt != nil || patch.ConversionCompletedAt != nil || patch.ConversionError != nil || patch.OriginalDeleted != nil {
		captureFailure := patch.Status != nil && *patch.Status == "failed" && patch.ConversionStatus == nil && patch.ConversionError != nil && patch.Mp4FileName == nil && patch.Mp4FilePath == nil && patch.Mp4FileSize == nil && patch.Mp4DurationSeconds == nil && patch.ConversionStartedAt == nil && patch.ConversionCompletedAt == nil && patch.OriginalDeleted == nil
		switch {
		case captureFailure:
			conditions = append(conditions, "conversion_status = 'pending'")
		case patch.ExpectedConversionStatus == nil || patch.ExpectedConversionGeneration == nil:
			conditions = append(conditions, "1 = 0")
			hasExpectation = true
		}
	}
	if patch.ExpectedConversionStatus != nil {
		hasExpectation = true
		conditions = append(conditions, "conversion_status = ?")
		conditionArgs = append(conditionArgs, defaultStringIfEmpty(derefString(patch.ExpectedConversionStatus), "pending"))
		if derefString(patch.ExpectedConversionStatus) == "converting" {
			if patch.ExpectedConversionStartedAt != nil {
				conditions = append(conditions, "conversion_started_at = ?")
				conditionArgs = append(conditionArgs, derefTime(patch.ExpectedConversionStartedAt))
			} else if patch.ExpectedConversionGeneration == nil {
				conditions = append(conditions, "conversion_started_at IS NULL")
			}
		}
	}
	if patch.ExpectedConversionGeneration != nil {
		hasExpectation = true
		conditions = append(conditions, "conversion_generation = ?")
		conditionArgs = append(conditionArgs, *patch.ExpectedConversionGeneration)
	}

	if len(set) == 0 {
		return false, nil
	}

	args = append(args, replayID)
	args = append(args, conditionArgs...)
	res, err := r.db.ExecContext(ctx, "UPDATE replay_sessions SET "+strings.Join(set, ", ")+" WHERE "+strings.Join(conditions, " AND "), args...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 && (hasExpectation || patch.Status != nil) {
		exists, err := r.replaySessionExists(ctx, replayID)
		if err != nil {
			return false, err
		}
		if exists && hasExpectation {
			return false, portscommon.ErrConflict
		}
		return exists, nil
	}
	return affected > 0, nil
}

func (r *Repository) ListPendingConversion(ctx context.Context, conversionStatuses []string, limit uint32) ([]media.ReplaySession, error) {
	statuses := sanitizeStatuses(conversionStatuses, []string{"pending", "queued"})
	query := `
SELECT
  id, dvr_id, camera_id, user_id, start_time, end_time, status, file_name, file_path, file_size,
  0 AS condominium_id, conversion_status, conversion_generation, mp4_file_name, mp4_file_path, mp4_file_size, mp4_duration_seconds,
  conversion_started_at, conversion_completed_at, conversion_error, original_deleted, created_at, updated_at, source_frame_rate, capture_generation
FROM replay_sessions
WHERE status = 'completed'
  AND conversion_status IN (` + placeholders(len(statuses)) + `)
ORDER BY id ASC
LIMIT ?
`
	args := make([]any, 0, len(statuses)+1)
	for _, status := range statuses {
		args = append(args, status)
	}
	args = append(args, sanitizeLimit(limit))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return collectReplaySessions(rows)
}

func (r *Repository) ListExpired(ctx context.Context, createdBefore time.Time, statuses []string, conversionStatuses []string, limit uint32) ([]media.ReplaySession, error) {
	replayStatuses := sanitizeStatuses(statuses, []string{"completed", "failed"})
	convStatuses := sanitizeStatuses(conversionStatuses, []string{"completed", "failed", "skipped"})

	query := `
SELECT
  id, dvr_id, camera_id, user_id, start_time, end_time, status, file_name, file_path, file_size,
  0 AS condominium_id, conversion_status, conversion_generation, mp4_file_name, mp4_file_path, mp4_file_size, mp4_duration_seconds,
  conversion_started_at, conversion_completed_at, conversion_error, original_deleted, created_at, updated_at, source_frame_rate, capture_generation
FROM replay_sessions
WHERE created_at < ?
  AND status IN (` + placeholders(len(replayStatuses)) + `)
  AND conversion_status IN (` + placeholders(len(convStatuses)) + `)
  AND retention_attempt = 0 AND ` + maintenancemysql.RetentionAllowedSQL("replay_sessions") + `
ORDER BY created_at ASC, id ASC
LIMIT ?
`

	args := make([]any, 0, 3+len(replayStatuses)+len(convStatuses))
	args = append(args, createdBefore.UTC())
	for _, status := range replayStatuses {
		args = append(args, status)
	}
	for _, status := range convStatuses {
		args = append(args, status)
	}
	args = append(args, string(portsmedia.MaintenanceReplay), sanitizeLimit(limit))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return collectReplaySessions(rows)
}

func (r *Repository) Delete(ctx context.Context, replayID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM replay_sessions WHERE id = ? AND retention_attempt = 0 AND `+
		maintenancemysql.RetentionAllowedSQL("replay_sessions"), replayID, string(portsmedia.MaintenanceReplay))
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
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

func scanReplaySession(r rowScanner) (media.ReplaySession, error) {
	var (
		id                    uint64
		dvrID                 uint64
		cameraID              uint64
		userID                sql.NullInt64
		startTime             time.Time
		endTime               sql.NullTime
		status                sql.NullString
		fileName              sql.NullString
		filePath              sql.NullString
		fileSize              sql.NullInt64
		condominiumID         uint64
		conversionStatus      string
		conversionGeneration  uint64
		mp4FileName           sql.NullString
		mp4FilePath           sql.NullString
		mp4FileSize           sql.NullInt64
		mp4Duration           sql.NullFloat64
		conversionStartedAt   sql.NullTime
		conversionCompletedAt sql.NullTime
		conversionError       sql.NullString
		originalDeleted       sql.NullBool
		createdAt             sql.NullTime
		updatedAt             sql.NullTime
		sourceFrameRate       string
		captureGeneration     uint64
	)

	err := r.Scan(
		&id,
		&dvrID,
		&cameraID,
		&userID,
		&startTime,
		&endTime,
		&status,
		&fileName,
		&filePath,
		&fileSize,
		&condominiumID,
		&conversionStatus,
		&conversionGeneration,
		&mp4FileName,
		&mp4FilePath,
		&mp4FileSize,
		&mp4Duration,
		&conversionStartedAt,
		&conversionCompletedAt,
		&conversionError,
		&originalDeleted,
		&createdAt,
		&updatedAt,
		&sourceFrameRate,
		&captureGeneration,
	)
	if err != nil {
		return media.ReplaySession{}, err
	}

	out := media.ReplaySession{
		ID:                   id,
		CondominiumID:        condominiumID,
		DvrID:                dvrID,
		CameraID:             cameraID,
		StartTime:            startTime,
		EndTime:              endTime.Time,
		Status:               "",
		FileName:             scanNullString(fileName),
		FilePath:             scanNullString(filePath),
		SourceFrameRate:      sourceFrameRate,
		ConversionStatus:     conversionStatus,
		ConversionGeneration: conversionGeneration,
		CaptureGeneration:    captureGeneration,
		Mp4FileName:          scanNullString(mp4FileName),
		Mp4FilePath:          scanNullString(mp4FilePath),
	}
	if status.Valid {
		out.Status = status.String
	}
	if userID.Valid {
		out.UserID = uint64(userID.Int64)
	}
	if fileSize.Valid {
		out.FileSize = uint64(fileSize.Int64)
	}
	if mp4FileSize.Valid {
		out.Mp4FileSize = uint64(mp4FileSize.Int64)
	}
	if mp4Duration.Valid {
		out.Mp4DurationSeconds = float32(mp4Duration.Float64)
	}
	if createdAt.Valid {
		out.CreatedAt = createdAt.Time
	}
	if updatedAt.Valid {
		out.UpdatedAt = updatedAt.Time
	}
	if conversionStartedAt.Valid {
		out.ConversionStartedAt = conversionStartedAt.Time.UTC()
	}
	out.OriginalDeleted = originalDeleted.Valid && originalDeleted.Bool
	return out, nil
}

func (r *Repository) replaySessionExists(ctx context.Context, replayID uint64) (bool, error) {
	var id uint64
	err := r.db.QueryRowContext(ctx, `SELECT id FROM replay_sessions WHERE id = ?`, replayID).Scan(&id)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, err
}

func collectReplaySessions(rows interface {
	Next() bool
	Err() error
	rowScanner
}) ([]media.ReplaySession, error) {
	items := make([]media.ReplaySession, 0)
	for rows.Next() {
		item, err := scanReplaySession(rows)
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

func placeholders(n int) string {
	if n <= 0 {
		return "?"
	}
	out := make([]string, n)
	for i := range out {
		out[i] = "?"
	}
	return strings.Join(out, ", ")
}

func sanitizeStatuses(values []string, defaults []string) []string {
	if len(values) == 0 {
		return defaults
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.ToLower(strings.TrimSpace(value))
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return defaults
	}
	return out
}

func sanitizeLimit(limit uint32) uint32 {
	return portscommon.NormalizeBatchLimit(limit, portscommon.MaxLegacyBatchLimit)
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

func derefFloat32(p *float32) float32 {
	if p == nil {
		return 0
	}
	return *p
}

func derefTime(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}

func derefBool(p *bool) bool {
	if p == nil {
		return false
	}
	return *p
}

func defaultStringIfEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

var _ portsmedia.ReplaySessionRepository = (*Repository)(nil)
