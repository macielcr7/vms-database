package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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
	return &Repository{db: db.WithRepository("media_recording_schedule")}
}

func (r *Repository) Create(ctx context.Context, p domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	daysJSON, err := json.Marshal(p.DaysOfWeek)
	if err != nil {
		return domainmedia.RecordingSchedule{}, err
	}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO recording_schedules (
  dvr_id, camera_id, user_id, schedule_name, enabled, start_time, end_time, days_of_week, status, next_run_time
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		p.DvrID,
		p.CameraID,
		nullUint64(p.UserID, p.UserID != 0),
		strings.TrimSpace(p.ScheduleName),
		p.Enabled,
		p.StartTime,
		p.EndTime,
		string(daysJSON),
		p.Status,
		nullTime(p.NextRunTime),
	)
	if err != nil {
		return domainmedia.RecordingSchedule{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return domainmedia.RecordingSchedule{}, err
	}
	return r.getByID(ctx, uint64(id))
}

func (r *Repository) List(ctx context.Context, filter portsmedia.RecordingScheduleListFilter, p portscommon.Pagination) ([]domainmedia.RecordingSchedule, uint64, error) {
	page := portscommon.NormalizePage(p.Page)
	perPage := portscommon.NormalizePerPage(p.PerPage)
	offset := (page - 1) * perPage

	countWhereSQL, countArgs := buildRecordingScheduleFilters(filter, "recording_schedules")

	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM recording_schedules%s`, countWhereSQL)
	var total uint64
	if err := r.db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	whereSQL, args := buildRecordingScheduleFilters(filter, "rs")
	query := recordingScheduleEffectiveQuery(fmt.Sprintf(`
%s
ORDER BY %s
LIMIT ? OFFSET ?
`, whereSQL, buildRecordingScheduleOrder(p.Sort, p.Order, "rs")))
	args = append(args, perPage, offset)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]domainmedia.RecordingSchedule, 0)
	for rows.Next() {
		item, err := scanSchedule(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) Update(ctx context.Context, scheduleID uint64, p domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error) {
	daysJSON, err := json.Marshal(p.DaysOfWeek)
	if err != nil {
		return domainmedia.RecordingSchedule{}, err
	}

	err = mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if _, err := getScheduleForUpdate(ctx, tx, scheduleID); err != nil {
			return err
		}

		_, err := tx.ExecContext(ctx, `
UPDATE recording_schedules
SET dvr_id = ?, camera_id = ?, user_id = ?, schedule_name = ?, enabled = ?, start_time = ?, end_time = ?, days_of_week = ?, status = ?, next_run_time = ?, updated_at = UTC_TIMESTAMP()
WHERE id = ?
`,
			p.DvrID,
			p.CameraID,
			nullUint64(p.UserID, p.UserID != 0),
			strings.TrimSpace(p.ScheduleName),
			p.Enabled,
			p.StartTime,
			p.EndTime,
			string(daysJSON),
			p.Status,
			nullTime(p.NextRunTime),
			scheduleID,
		)
		return err
	})
	if err != nil {
		return domainmedia.RecordingSchedule{}, err
	}

	return r.getByID(ctx, scheduleID)
}

func (r *Repository) Delete(ctx context.Context, scheduleID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM recording_schedules WHERE id = ?`, scheduleID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) ListDue(ctx context.Context, now time.Time, limit uint32) ([]domainmedia.RecordingSchedule, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  rs.id,
  rs.dvr_id,
  rs.camera_id,
  rs.user_id,
  rs.schedule_name,
  CASE
    WHEN schedule_binding.id IS NOT NULL THEN schedule_binding.recording_policy_id
    ELSE COALESCE(
      camera_binding.recording_policy_id,
      group_binding.recording_policy_id
    )
  END AS profile_id,
  CASE
    WHEN schedule_binding.id IS NOT NULL THEN COALESCE(
      schedule_binding.retention_days,
      schedule_policy.retention_days
    )
    ELSE COALESCE(
      camera_binding.retention_days,
      camera_policy.retention_days,
      group_binding.retention_days,
      group_policy.retention_days
    )
  END AS retention_days,
  rs.enabled,
  rs.start_time,
  rs.end_time,
  rs.days_of_week,
  rs.status,
  rs.last_run_time,
  rs.next_run_time,
  rs.created_at,
  rs.updated_at
FROM recording_schedules rs
LEFT JOIN recording_policy_bindings schedule_binding
  ON schedule_binding.scope_kind = 'recording_schedule'
 AND schedule_binding.scope_id = rs.id
LEFT JOIN recording_policies schedule_policy
  ON schedule_policy.id = schedule_binding.recording_policy_id
LEFT JOIN recording_policy_bindings camera_binding
  ON camera_binding.scope_kind = 'camera'
 AND camera_binding.scope_id = rs.camera_id
LEFT JOIN recording_policies camera_policy
  ON camera_policy.id = camera_binding.recording_policy_id
LEFT JOIN recording_policy_bindings group_binding
  ON group_binding.id = (
    SELECT rpb.id
    FROM recording_policy_bindings rpb
    JOIN camera_groups cg ON cg.id = rpb.scope_id
    WHERE rpb.scope_kind = 'camera_group'
      AND cg.dvr_id = rs.dvr_id
      AND JSON_CONTAINS(cg.camera_ids_json, JSON_ARRAY(rs.camera_id))
    ORDER BY rpb.updated_at DESC, rpb.id DESC
    LIMIT 1
  )
LEFT JOIN recording_policies group_policy
  ON group_policy.id = group_binding.recording_policy_id
WHERE rs.enabled = TRUE
  AND rs.status = 'active'
  AND (rs.next_run_time IS NULL OR rs.next_run_time <= ?)
ORDER BY COALESCE(rs.next_run_time, rs.created_at) ASC, rs.id ASC
LIMIT ?
`, now.UTC(), sanitizeLimit(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]domainmedia.RecordingSchedule, 0)
	for rows.Next() {
		item, err := scanSchedule(rows)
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

func (r *Repository) UpdateRun(ctx context.Context, scheduleID uint64, lastRun *time.Time, nextRun time.Time) (bool, error) {
	var lastRunValue any
	if lastRun != nil && !lastRun.IsZero() {
		lastRunValue = lastRun.UTC()
	}

	res, err := r.db.ExecContext(ctx, `
UPDATE recording_schedules
SET last_run_time = ?, next_run_time = ?
WHERE id = ?
`, lastRunValue, nextRun.UTC(), scheduleID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) getByID(ctx context.Context, scheduleID uint64) (domainmedia.RecordingSchedule, error) {
	row := r.db.QueryRowContext(ctx, recordingScheduleEffectiveQuery(`
WHERE rs.id = ?
`), scheduleID)
	return scanSchedule(row)
}

func getScheduleForUpdate(ctx context.Context, tx *mysqldb.Tx, scheduleID uint64) (domainmedia.RecordingSchedule, error) {
	row := tx.QueryRowContext(ctx, `
SELECT
  id, dvr_id, camera_id, user_id, schedule_name, NULL AS profile_id, NULL AS retention_days, enabled, start_time, end_time, days_of_week,
  status, last_run_time, next_run_time, created_at, updated_at
FROM recording_schedules
WHERE id = ?
FOR UPDATE
`, scheduleID)
	return scanSchedule(row)
}

func buildRecordingScheduleFilters(filter portsmedia.RecordingScheduleListFilter, tableAlias string) (string, []any) {
	conditions := make([]string, 0, 5)
	args := make([]any, 0, 5)

	column := func(name string) string {
		if strings.TrimSpace(tableAlias) == "" {
			return name
		}
		return tableAlias + "." + name
	}

	if filter.ScheduleID != 0 {
		conditions = append(conditions, column("id")+" = ?")
		args = append(args, filter.ScheduleID)
	}
	if filter.DvrID != 0 {
		conditions = append(conditions, column("dvr_id")+" = ?")
		args = append(args, filter.DvrID)
	}
	if filter.CameraID != 0 {
		conditions = append(conditions, column("camera_id")+" = ?")
		args = append(args, filter.CameraID)
	}
	if status := strings.ToLower(strings.TrimSpace(filter.Status)); status != "" {
		conditions = append(conditions, column("status")+" = ?")
		args = append(args, status)
	}
	if filter.Enabled != nil {
		conditions = append(conditions, column("enabled")+" = ?")
		args = append(args, *filter.Enabled)
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		conditions = append(conditions, column("schedule_name")+" LIKE ?")
		args = append(args, "%"+query+"%")
	}

	if len(conditions) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func buildRecordingScheduleOrder(sort, order, tableAlias string) string {
	column := "updated_at"
	switch strings.TrimSpace(sort) {
	case "id":
		column = "id"
	case "schedule_name":
		column = "schedule_name"
	case "start_time":
		column = "start_time"
	case "end_time":
		column = "end_time"
	case "status":
		column = "status"
	case "next_run_time":
		column = "next_run_time"
	case "updated_at":
		column = "updated_at"
	}

	direction := "DESC"
	if strings.EqualFold(strings.TrimSpace(order), "asc") {
		direction = "ASC"
	}

	if strings.TrimSpace(tableAlias) != "" {
		column = tableAlias + "." + column
		return fmt.Sprintf("%s %s, %s.id DESC", column, direction, tableAlias)
	}

	return fmt.Sprintf("%s %s, id DESC", column, direction)
}

func recordingScheduleEffectiveQuery(suffix string) string {
	return fmt.Sprintf(`
SELECT
  rs.id,
  rs.dvr_id,
  rs.camera_id,
  rs.user_id,
  rs.schedule_name,
  CASE
    WHEN schedule_binding.id IS NOT NULL THEN schedule_binding.recording_policy_id
    ELSE COALESCE(
      camera_binding.recording_policy_id,
      group_binding.recording_policy_id
    )
  END AS profile_id,
  CASE
    WHEN schedule_binding.id IS NOT NULL THEN COALESCE(
      schedule_binding.retention_days,
      schedule_policy.retention_days
    )
    ELSE COALESCE(
      camera_binding.retention_days,
      camera_policy.retention_days,
      group_binding.retention_days,
      group_policy.retention_days
    )
  END AS retention_days,
  rs.enabled,
  rs.start_time,
  rs.end_time,
  rs.days_of_week,
  rs.status,
  rs.last_run_time,
  rs.next_run_time,
  rs.created_at,
  rs.updated_at
FROM recording_schedules rs
LEFT JOIN recording_policy_bindings schedule_binding
  ON schedule_binding.scope_kind = 'recording_schedule'
 AND schedule_binding.scope_id = rs.id
LEFT JOIN recording_policies schedule_policy
  ON schedule_policy.id = schedule_binding.recording_policy_id
LEFT JOIN recording_policy_bindings camera_binding
  ON camera_binding.scope_kind = 'camera'
 AND camera_binding.scope_id = rs.camera_id
LEFT JOIN recording_policies camera_policy
  ON camera_policy.id = camera_binding.recording_policy_id
LEFT JOIN recording_policy_bindings group_binding
  ON group_binding.id = (
    SELECT rpb.id
    FROM recording_policy_bindings rpb
    JOIN camera_groups cg ON cg.id = rpb.scope_id
    WHERE rpb.scope_kind = 'camera_group'
      AND cg.dvr_id = rs.dvr_id
      AND JSON_CONTAINS(cg.camera_ids_json, JSON_ARRAY(rs.camera_id))
    ORDER BY rpb.updated_at DESC, rpb.id DESC
    LIMIT 1
  )
LEFT JOIN recording_policies group_policy
  ON group_policy.id = group_binding.recording_policy_id
%s`, suffix)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSchedule(scanner rowScanner) (domainmedia.RecordingSchedule, error) {
	var (
		item          domainmedia.RecordingSchedule
		userID        sql.NullInt64
		profileID     sql.NullInt64
		retentionDays sql.NullInt64
		daysRaw       sql.NullString
		lastRun       sql.NullTime
		nextRun       sql.NullTime
		createdAt     sql.NullTime
		updatedAt     sql.NullTime
	)

	if err := scanner.Scan(
		&item.ID,
		&item.DvrID,
		&item.CameraID,
		&userID,
		&item.ScheduleName,
		&profileID,
		&retentionDays,
		&item.Enabled,
		&item.StartTime,
		&item.EndTime,
		&daysRaw,
		&item.Status,
		&lastRun,
		&nextRun,
		&createdAt,
		&updatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.RecordingSchedule{}, portscommon.ErrNotFound
		}
		return domainmedia.RecordingSchedule{}, err
	}

	if userID.Valid {
		item.UserID = uint64(userID.Int64)
	}
	if profileID.Valid {
		item.ProfileID = uint64(profileID.Int64)
	}
	if retentionDays.Valid {
		item.RetentionDays = uint32(retentionDays.Int64)
	}
	if daysRaw.Valid && daysRaw.String != "" {
		_ = json.Unmarshal([]byte(daysRaw.String), &item.DaysOfWeek)
	}
	if lastRun.Valid {
		item.LastRunTime = lastRun.Time.UTC()
	}
	if nextRun.Valid {
		item.NextRunTime = nextRun.Time.UTC()
	}
	if createdAt.Valid {
		item.CreatedAt = createdAt.Time.UTC()
	}
	if updatedAt.Valid {
		item.UpdatedAt = updatedAt.Time.UTC()
	}

	return item, nil
}

func sanitizeLimit(limit uint32) uint32 {
	if limit == 0 {
		return 100
	}
	return limit
}

func nullUint64(value uint64, valid bool) sql.NullInt64 {
	if !valid || value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}

func nullUint32(value uint32, valid bool) sql.NullInt64 {
	if !valid || value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}

func nullTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}

var _ portsmedia.RecordingScheduleRepository = (*Repository)(nil)
