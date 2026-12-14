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
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("media_recording")}
}

func (r *Repository) Create(ctx context.Context, p portsmedia.RecordingCreateParams) (media.Recording, error) {
	var recordingID uint64
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		id, _, err := CreateInTx(ctx, tx, p)
		recordingID = id
		return err
	})
	if err != nil {
		return media.Recording{}, err
	}
	return r.Get(ctx, recordingID)
}

func (r *Repository) List(ctx context.Context, filter portsmedia.RecordingListFilter, p portscommon.Pagination) ([]media.Recording, uint64, error) {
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
FROM recordings r
JOIN dvrs d ON d.id = r.dvr_id
WHERE (? = 0 OR r.dvr_id = ?)
  AND (? = 0 OR r.camera_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = '' OR r.status COLLATE utf8mb4_unicode_ci = CAST(? AS CHAR))
  AND (? = '' OR (
    r.file_name COLLATE utf8mb4_unicode_ci LIKE ?
    OR r.file_path COLLATE utf8mb4_unicode_ci LIKE ?
    OR r.status_message COLLATE utf8mb4_unicode_ci LIKE ?
  ))
`
	args := []any{
		filter.DvrID, filter.DvrID, filter.CameraID, filter.CameraID, filter.CondominiumID, filter.CondominiumID,
		status, status, query, queryLike, queryLike, queryLike,
	}
	if w := filter.Window; w != nil {
		selection += ` AND r.start_time < ? AND (r.end_time > ? OR (r.end_time IS NULL AND r.status IN ('pending', 'processing')))`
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
  r.id, r.dvr_id, r.camera_id, r.user_id, r.file_name, r.file_path, r.file_size, r.duration, r.start_time, r.end_time,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  r.recording_type, r.status, r.status_message, r.retention_days, r.replacement_recording_id, r.root_recording_id, r.conversion_status, r.conversion_generation, r.mp4_file_name, r.mp4_file_path, r.mp4_file_size, r.mp4_duration_seconds,
  r.conversion_started_at, r.conversion_completed_at, r.conversion_error, r.original_deleted, r.created_at, r.updated_at, r.source_frame_rate, r.continuation_generation, r.captured_duration_ms
%s
ORDER BY %s
LIMIT ? OFFSET ?
`, selection, orderBy), append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items, err := collectRecordings(rows)
	if err != nil {
		return nil, 0, err
	}
	return items, uint64(totalI64), nil
}

func (r *Repository) Get(ctx context.Context, recordingID uint64) (media.Recording, error) {
	return getRecording(ctx, r.db, recordingID)
}

func getRecording(ctx context.Context, db mysqldb.DBTX, recordingID uint64) (media.Recording, error) {
	row := db.QueryRowContext(ctx, `
SELECT
  r.id, r.dvr_id, r.camera_id, r.user_id, r.file_name, r.file_path, r.file_size, r.duration, r.start_time, r.end_time,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  r.recording_type, r.status, r.status_message, r.retention_days, r.replacement_recording_id, r.root_recording_id, r.conversion_status, r.conversion_generation, r.mp4_file_name, r.mp4_file_path, r.mp4_file_size, r.mp4_duration_seconds,
  r.conversion_started_at, r.conversion_completed_at, r.conversion_error, r.original_deleted, r.created_at, r.updated_at, r.source_frame_rate, r.continuation_generation, r.captured_duration_ms
FROM recordings r
JOIN dvrs d ON d.id = r.dvr_id
WHERE r.id = ?
`, recordingID)

	item, err := scanRecording(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return media.Recording{}, portscommon.ErrNotFound
		}
		return media.Recording{}, err
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, recordingID uint64, patch portsmedia.RecordingUpdatePatch) (bool, error) {
	set := make([]string, 0, 12)
	args := make([]any, 0, 16)
	conditions := []string{"id = ?", "retention_attempt = 0"}
	conditionArgs := make([]any, 0, 3)
	hasExpectation := false

	if patch.FileSize != nil {
		set = append(set, "file_size = ?")
		args = append(args, int64(derefUint64(patch.FileSize)))
	}
	if patch.CapturedDurationMS != nil {
		// Preserve the first successful measurement across retries.
		set = append(set, "captured_duration_ms = COALESCE(captured_duration_ms, ?)")
		args = append(args, *patch.CapturedDurationMS)
	}
	if patch.SourceFrameRate != nil {
		set = append(set, "source_frame_rate = ?")
		args = append(args, *patch.SourceFrameRate)
	}
	if patch.DurationSeconds != nil {
		set = append(set, "duration = ?")
		args = append(args, int32(derefUint32(patch.DurationSeconds)))
	}
	if patch.Status != nil {
		status := defaultStringIfEmpty(derefString(patch.Status), "pending")
		set = append(set, "status = ?")
		args = append(args, status)
		if status == "processing" {
			conditions = append(conditions, "status IN ('pending', 'processing')")
		}
		if status == "failed" {
			conditions = append(conditions, "status IN ('pending', 'processing', 'failed')")
		}
	}
	if patch.Status != nil || patch.SourceFrameRate != nil || patch.CapturedDurationMS != nil {
		conditions = append(conditions, "continuation_generation = 0")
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
	if patch.ReplacementRecordingID != nil {
		// The legacy setter can initialize the link but cannot overwrite a reserved successor.
		hasExpectation = true
		conditions = append(conditions, "(replacement_recording_id IS NULL OR replacement_recording_id = ?)")
		conditionArgs = append(conditionArgs, *patch.ReplacementRecordingID)
		if derefUint64(patch.ReplacementRecordingID) == 0 {
			set = append(set, "replacement_recording_id = NULL")
		} else {
			set = append(set, "replacement_recording_id = ?")
			args = append(args, derefUint64(patch.ReplacementRecordingID))
		}
	}
	if patch.RootRecordingID != nil {
		set = append(set, "root_recording_id = ?")
		args = append(args, derefUint64(patch.RootRecordingID))
	}
	if patch.ConversionStatus != nil {
		switch *patch.ConversionStatus {
		case "queued":
			// Requeueing a failed/skipped attempt is explicit and starts a new generation.
			set = append(set, "conversion_generation = conversion_generation + CASE WHEN conversion_status IN ('failed', 'skipped') THEN 1 ELSE 0 END", "conversion_reconcile_at = NULL")
			if patch.ExpectedConversionStatus == nil || patch.ExpectedConversionGeneration == nil {
				conditions = append(conditions, "conversion_status IN ('pending', 'queued')")
			} else {
				conditions = append(conditions, "conversion_status IN ('pending', 'queued', 'failed', 'skipped')")
			}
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
		case "pending":
			conditions = append(conditions, "conversion_status = 'pending'")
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
		if patch.ExpectedConversionStatus == nil || patch.ExpectedConversionGeneration == nil {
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

	args = append(args, recordingID)
	args = append(args, conditionArgs...)
	res, err := r.db.ExecContext(ctx, "UPDATE recordings SET "+strings.Join(set, ", ")+" WHERE "+strings.Join(conditions, " AND "), args...)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 && (hasExpectation || patch.Status != nil) {
		exists, err := r.recordingExists(ctx, recordingID)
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

func (r *Repository) ListPendingConversion(ctx context.Context, conversionStatuses []string, limit uint32) ([]media.Recording, error) {
	statuses := sanitizeStatuses(conversionStatuses, []string{"pending", "queued"})
	query := `
SELECT
  r.id, r.dvr_id, r.camera_id, r.user_id, r.file_name, r.file_path, r.file_size, r.duration, r.start_time, r.end_time,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  r.recording_type, r.status, r.status_message, r.retention_days, r.replacement_recording_id, r.root_recording_id, r.conversion_status, r.conversion_generation, r.mp4_file_name, r.mp4_file_path, r.mp4_file_size, r.mp4_duration_seconds,
  r.conversion_started_at, r.conversion_completed_at, r.conversion_error, r.original_deleted, r.created_at, r.updated_at, r.source_frame_rate, r.continuation_generation, r.captured_duration_ms
FROM recordings r
JOIN dvrs d ON d.id = r.dvr_id
WHERE r.status = 'completed'
  AND r.conversion_status IN (` + placeholders(len(statuses)) + `)
ORDER BY r.id ASC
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

	return collectRecordings(rows)
}

func (r *Repository) ListExpired(ctx context.Context, referenceTime time.Time, defaultRetentionDays uint32, statuses []string, conversionStatuses []string, limit uint32) ([]media.Recording, error) {
	recStatuses := sanitizeStatuses(statuses, []string{"completed", "failed"})
	convStatuses := sanitizeStatuses(conversionStatuses, []string{"completed", "failed", "skipped"})

	// Use the shortest positive override or the fallback to bound the date scan.
	// Zero-day overrides use their own index branch. Local clocks with offset
	// transitions use the exact age check because TIMESTAMP ranges can be ambiguous.
	query := `
SELECT
  r.id, r.dvr_id, r.camera_id, r.user_id, r.file_name, r.file_path, r.file_size, r.duration, r.start_time, r.end_time,
  COALESCE(d.condominium_id, 0) AS condominium_id,
  r.recording_type, r.status, r.status_message, r.retention_days, r.replacement_recording_id, r.root_recording_id, r.conversion_status, r.conversion_generation, r.mp4_file_name, r.mp4_file_path, r.mp4_file_size, r.mp4_duration_seconds,
  r.conversion_started_at, r.conversion_completed_at, r.conversion_error, r.original_deleted, r.created_at, r.updated_at, r.source_frame_rate, r.continuation_generation, r.captured_duration_ms
FROM recordings r
JOIN dvrs d ON d.id = r.dvr_id
WHERE UNIX_TIMESTAMP(?) - UNIX_TIMESTAMP(r.created_at) >= (COALESCE(r.retention_days, ?) * 86400)
  AND (
    r.retention_days = 0
    OR NOT (
      @@session.time_zone IN ('UTC', 'Etc/UTC')
      OR LEFT(@@session.time_zone, 1) IN ('+', '-')
      OR (@@session.time_zone = 'SYSTEM' AND @@system_time_zone = 'UTC')
    )
    OR r.created_at <= FROM_UNIXTIME(GREATEST(
      CAST(UNIX_TIMESTAMP(?) AS DECIMAL(20,6)) - COALESCE(LEAST(?, (
        SELECT MIN(retention_days) FROM recordings WHERE retention_days > 0
      )), ?) * 86400,
      1
    ))
  )
  AND r.status IN (` + placeholders(len(recStatuses)) + `)
  AND r.conversion_status IN (` + placeholders(len(convStatuses)) + `)
  AND r.retention_attempt = 0 AND ` + maintenancemysql.RetentionAllowedSQL("r") + `
ORDER BY r.created_at ASC, r.id ASC
LIMIT ?
`

	args := make([]any, 0, 7+len(recStatuses)+len(convStatuses))
	referenceUTC := referenceTime.UTC()
	args = append(args, referenceUTC, defaultRetentionDays, referenceUTC, defaultRetentionDays, defaultRetentionDays)
	for _, status := range recStatuses {
		args = append(args, status)
	}
	for _, status := range convStatuses {
		args = append(args, status)
	}
	args = append(args, string(portsmedia.MaintenanceRecording), sanitizeLimit(limit))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return collectRecordings(rows)
}

func (r *Repository) Delete(ctx context.Context, recordingID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM recordings WHERE id = ? AND retention_attempt = 0 AND `+
		maintenancemysql.RetentionAllowedSQL("recordings"), recordingID, string(portsmedia.MaintenanceRecording))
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

func scanRecording(r rowScanner) (media.Recording, error) {
	var (
		id                     uint64
		dvrID                  uint64
		cameraID               uint64
		userID                 sql.NullInt64
		fileName               string
		filePath               string
		fileSize               sql.NullInt64
		duration               sql.NullInt32
		startTime              time.Time
		endTime                sql.NullTime
		condominiumID          uint64
		recordingType          string
		status                 string
		statusMessage          sql.NullString
		retentionDays          sql.NullInt64
		replacementRecordingID sql.NullInt64
		rootRecordingID        sql.NullInt64
		conversionStatus       string
		conversionGeneration   uint64
		mp4FileName            sql.NullString
		mp4FilePath            sql.NullString
		mp4FileSize            sql.NullInt64
		mp4Duration            sql.NullFloat64
		conversionStartedAt    sql.NullTime
		conversionCompletedAt  sql.NullTime
		conversionError        sql.NullString
		originalDeleted        sql.NullBool
		createdAt              sql.NullTime
		updatedAt              sql.NullTime
		sourceFrameRate        string
		continuationGeneration uint64
		captured               *uint64
	)

	err := r.Scan(
		&id,
		&dvrID,
		&cameraID,
		&userID,
		&fileName,
		&filePath,
		&fileSize,
		&duration,
		&startTime,
		&endTime,
		&condominiumID,
		&recordingType,
		&status,
		&statusMessage,
		&retentionDays,
		&replacementRecordingID,
		&rootRecordingID,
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
		&continuationGeneration,
		&captured,
	)
	if err != nil {
		return media.Recording{}, err
	}

	out := media.Recording{
		ID:                     id,
		CondominiumID:          condominiumID,
		DvrID:                  dvrID,
		CameraID:               cameraID,
		FileName:               fileName,
		FilePath:               filePath,
		SourceFrameRate:        sourceFrameRate,
		CapturedDurationMS:     captured,
		RecordingType:          recordingType,
		Status:                 status,
		StatusMessage:          scanNullString(statusMessage),
		RetentionDays:          uint32(retentionDays.Int64),
		ReplacementRecordingID: 0,
		RootRecordingID:        0,
		ContinuationGeneration: continuationGeneration,
		ConversionStatus:       conversionStatus,
		ConversionGeneration:   conversionGeneration,
		Mp4FileName:            scanNullString(mp4FileName),
		Mp4FilePath:            scanNullString(mp4FilePath),
		StartTime:              startTime,
		EndTime:                endTime.Time,
	}
	if userID.Valid {
		out.UserID = uint64(userID.Int64)
	}
	if fileSize.Valid {
		out.FileSize = uint64(fileSize.Int64)
	}
	if duration.Valid {
		out.DurationSeconds = uint32(duration.Int32)
	}
	if mp4FileSize.Valid {
		out.Mp4FileSize = uint64(mp4FileSize.Int64)
	}
	if replacementRecordingID.Valid {
		out.ReplacementRecordingID = uint64(replacementRecordingID.Int64)
	}
	if rootRecordingID.Valid {
		out.RootRecordingID = uint64(rootRecordingID.Int64)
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

func (r *Repository) recordingExists(ctx context.Context, recordingID uint64) (bool, error) {
	var id uint64
	err := r.db.QueryRowContext(ctx, `SELECT id FROM recordings WHERE id = ?`, recordingID).Scan(&id)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return false, err
}

func collectRecordings(rows interface {
	Next() bool
	Err() error
	rowScanner
}) ([]media.Recording, error) {
	items := make([]media.Recording, 0)
	for rows.Next() {
		item, err := scanRecording(rows)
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

func derefUint32(p *uint32) uint32 {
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

func defaultStringIfEmpty(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

var _ portsmedia.RecordingRepository = (*Repository)(nil)
