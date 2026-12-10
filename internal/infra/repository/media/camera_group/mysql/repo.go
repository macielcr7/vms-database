package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	mysqlstd "github.com/go-sql-driver/mysql"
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
	return &Repository{db: db.WithRepository("media_camera_group")}
}

func (r *Repository) ListVisible(ctx context.Context, userID, roleID uint64) ([]domainmedia.CameraGroup, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  id, name, owner_user_id, shared_role_id, dvr_id, recording_profile_id, recording_retention_days, camera_ids_json, created_at, updated_at
FROM camera_groups
WHERE owner_user_id = ?
   OR (shared_role_id IS NOT NULL AND shared_role_id = ?)
ORDER BY updated_at DESC, id DESC
`, userID, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainmedia.CameraGroup, 0)
	for rows.Next() {
		item, scanErr := scanCameraGroup(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) Create(ctx context.Context, p portsmedia.CameraGroupParams) (domainmedia.CameraGroup, error) {
	cameraIDsJSON, err := json.Marshal(p.CameraIDs)
	if err != nil {
		return domainmedia.CameraGroup{}, err
	}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO camera_groups (
  name, owner_user_id, shared_role_id, dvr_id, camera_ids_json
) VALUES (
  ?, ?, ?, ?, ?
)
`,
		strings.TrimSpace(p.Name),
		p.OwnerUserID,
		nullUint64(p.SharedRoleID, p.SharedWithRole && p.SharedRoleID != 0),
		p.DvrID,
		string(cameraIDsJSON),
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return domainmedia.CameraGroup{}, portscommon.ErrConflict
		}
		return domainmedia.CameraGroup{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return domainmedia.CameraGroup{}, portscommon.ErrConflict
		}
		return domainmedia.CameraGroup{}, err
	}
	return r.getVisibleByID(ctx, uint64(id), p.OwnerUserID, p.SharedRoleID)
}

func (r *Repository) Update(ctx context.Context, groupID uint64, p portsmedia.CameraGroupParams) (domainmedia.CameraGroup, error) {
	cameraIDsJSON, err := json.Marshal(p.CameraIDs)
	if err != nil {
		return domainmedia.CameraGroup{}, err
	}

	err = mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getGroupForUpdate(ctx, tx, groupID)
		if err != nil {
			return err
		}
		if current.OwnerUserID != p.OwnerUserID {
			return portscommon.ErrNotFound
		}

		_, err = tx.ExecContext(ctx, `
UPDATE camera_groups
SET name = ?, shared_role_id = ?, dvr_id = ?, camera_ids_json = ?, updated_at = UTC_TIMESTAMP()
WHERE id = ?
`,
			strings.TrimSpace(p.Name),
			nullUint64(p.SharedRoleID, p.SharedWithRole && p.SharedRoleID != 0),
			p.DvrID,
			string(cameraIDsJSON),
			groupID,
		)
		return err
	})
	if err != nil {
		return domainmedia.CameraGroup{}, err
	}

	return r.getVisibleByID(ctx, groupID, p.OwnerUserID, p.SharedRoleID)
}

func (r *Repository) Delete(ctx context.Context, groupID, ownerUserID uint64) (bool, error) {
	var deleted bool
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getGroupForUpdate(ctx, tx, groupID)
		if err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil
			}
			return err
		}
		if current.OwnerUserID != ownerUserID {
			return portscommon.ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM camera_groups WHERE id = ?`, groupID); err != nil {
			return err
		}
		deleted = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return deleted, nil
}

func (r *Repository) getVisibleByID(ctx context.Context, groupID, userID, roleID uint64) (domainmedia.CameraGroup, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, name, owner_user_id, shared_role_id, dvr_id, recording_profile_id, recording_retention_days, camera_ids_json, created_at, updated_at
FROM camera_groups
WHERE id = ?
  AND (owner_user_id = ? OR (shared_role_id IS NOT NULL AND shared_role_id = ?))
`, groupID, userID, roleID)
	return scanCameraGroup(row)
}

func getGroupForUpdate(ctx context.Context, tx *mysqldb.Tx, groupID uint64) (domainmedia.CameraGroup, error) {
	row := tx.QueryRowContext(ctx, `
SELECT
  id, name, owner_user_id, shared_role_id, dvr_id, recording_profile_id, recording_retention_days, camera_ids_json, created_at, updated_at
FROM camera_groups
WHERE id = ?
FOR UPDATE
	`, groupID)
	return scanCameraGroup(row)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCameraGroup(row rowScanner) (domainmedia.CameraGroup, error) {
	var (
		item                   domainmedia.CameraGroup
		sharedRoleID           sql.NullInt64
		recordingProfileID     sql.NullInt64
		recordingRetentionDays sql.NullInt64
		cameraIDsJSON          string
	)
	if err := row.Scan(
		&item.ID,
		&item.Name,
		&item.OwnerUserID,
		&sharedRoleID,
		&item.DvrID,
		&recordingProfileID,
		&recordingRetentionDays,
		&cameraIDsJSON,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.CameraGroup{}, portscommon.ErrNotFound
		}
		return domainmedia.CameraGroup{}, err
	}
	if sharedRoleID.Valid {
		item.SharedWithRole = true
		item.SharedRoleID = uint64(sharedRoleID.Int64)
	}
	if recordingProfileID.Valid {
		item.RecordingProfileID = uint64(recordingProfileID.Int64)
	}
	if recordingRetentionDays.Valid {
		item.RecordingRetentionDays = uint32(recordingRetentionDays.Int64)
	}
	if err := json.Unmarshal([]byte(cameraIDsJSON), &item.CameraIDs); err != nil {
		return domainmedia.CameraGroup{}, err
	}
	return item, nil
}

func nullUint64(value uint64, valid bool) sql.NullInt64 {
	if !valid || value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}

func isDuplicateKeyErr(err error) bool {
	var mysqlErr *mysqlstd.MySQLError
	if !errors.As(err, &mysqlErr) {
		return false
	}
	return mysqlErr.Number == 1062
}
