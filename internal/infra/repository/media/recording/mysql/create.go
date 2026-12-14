package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	periodmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
)

// CreateInTx creates the recording and its storage path inside the caller's transaction.
func CreateInTx(ctx context.Context, tx *mysqldb.Tx, p portsmedia.RecordingCreateParams) (uint64, string, error) {
	if err := periodmysql.LockAndCheckAuto(ctx, tx, p.CameraID, p.StartTime, p.EndTime); err != nil {
		return 0, "", err
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO recordings (
  dvr_id, camera_id, user_id, file_name, file_path, file_size, duration, start_time, end_time,
  recording_type, status, schedule_id, retention_days, root_recording_id, conversion_status
) VALUES (
  ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, 'pending', ?, ?, 0, 'pending'
)
`,
		p.DvrID,
		p.CameraID,
		sql.NullInt64{Int64: int64(p.UserID), Valid: p.UserID != 0},
		p.FileName,
		p.FilePath,
		sql.NullInt32{Int32: int32(p.DurationSeconds), Valid: true},
		p.StartTime,
		p.EndTime,
		p.RecordingType,
		sql.NullInt64{Int64: int64(p.ScheduleID), Valid: p.ScheduleID != 0},
		sql.NullInt64{Int64: int64(p.RetentionDays), Valid: p.RetentionDays != 0},
	)
	if err != nil {
		return 0, "", err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, "", err
	}
	recordingID := uint64(id)

	filePath := p.FilePath
	if p.FileName == "" || filePath == "" {
		var createdAtDB time.Time
		if err := tx.QueryRowContext(ctx, `SELECT created_at FROM recordings WHERE id = ?`, recordingID).Scan(&createdAtDB); err != nil {
			return 0, "", err
		}
		if createdAtDB.IsZero() {
			return 0, "", fmt.Errorf("recording created_at lookup returned zero value for id %d", recordingID)
		}
		createdAt := createdAtDB.UTC()

		fileName := fmt.Sprintf("recording_%d.dav", recordingID)
		filePath = fmt.Sprintf("recordings/%04d/%02d/%02d/%s", createdAt.Year(), createdAt.Month(), createdAt.Day(), fileName)
		if _, err := tx.ExecContext(ctx, `
UPDATE recordings
SET file_name = ?, file_path = ?
WHERE id = ?
`, fileName, filePath, recordingID); err != nil {
			return 0, "", err
		}
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE recordings
SET root_recording_id = ?
WHERE id = ?
`, recordingID, recordingID); err != nil {
		return 0, "", err
	}
	return recordingID, filePath, nil
}
