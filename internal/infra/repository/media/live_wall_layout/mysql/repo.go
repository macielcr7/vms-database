package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
	return &Repository{db: db.WithRepository("media_live_wall_layout")}
}

func (r *Repository) ListVisible(ctx context.Context, userID, roleID uint64) ([]domainmedia.LiveWallLayout, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  id, name, owner_user_id, shared_role_id, dvr_id, grid_preset, camera_ids_json, created_at, updated_at
FROM live_wall_layouts
WHERE owner_user_id = ?
   OR (shared_role_id IS NOT NULL AND shared_role_id = ?)
ORDER BY updated_at DESC, id DESC
`, userID, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainmedia.LiveWallLayout, 0)
	for rows.Next() {
		item, scanErr := scanLiveWallLayout(rows)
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

func (r *Repository) Create(ctx context.Context, p portsmedia.LiveWallLayoutParams) (domainmedia.LiveWallLayout, error) {
	cameraIDsJSON, err := json.Marshal(p.CameraIDs)
	if err != nil {
		return domainmedia.LiveWallLayout{}, err
	}

	res, err := r.db.ExecContext(ctx, `
INSERT INTO live_wall_layouts (
  name, owner_user_id, shared_role_id, dvr_id, grid_preset, camera_ids_json
) VALUES (
  ?, ?, ?, ?, ?, ?
)
`,
		strings.TrimSpace(p.Name),
		p.OwnerUserID,
		nullUint64(p.SharedRoleID, p.SharedWithRole && p.SharedRoleID != 0),
		p.DvrID,
		p.GridPreset,
		string(cameraIDsJSON),
	)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return domainmedia.LiveWallLayout{}, portscommon.ErrConflict
		}
		return domainmedia.LiveWallLayout{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return domainmedia.LiveWallLayout{}, portscommon.ErrConflict
		}
		return domainmedia.LiveWallLayout{}, err
	}
	return r.getVisibleByID(ctx, uint64(id), p.OwnerUserID, p.SharedRoleID)
}

func (r *Repository) Update(ctx context.Context, layoutID uint64, p portsmedia.LiveWallLayoutParams) (domainmedia.LiveWallLayout, error) {
	cameraIDsJSON, err := json.Marshal(p.CameraIDs)
	if err != nil {
		return domainmedia.LiveWallLayout{}, err
	}

	err = mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getLayoutForUpdate(ctx, tx, layoutID)
		if err != nil {
			return err
		}
		if current.OwnerUserID != p.OwnerUserID {
			return portscommon.ErrNotFound
		}

		_, err = tx.ExecContext(ctx, `
UPDATE live_wall_layouts
SET name = ?, shared_role_id = ?, dvr_id = ?, grid_preset = ?, camera_ids_json = ?, updated_at = UTC_TIMESTAMP()
WHERE id = ?
`,
			strings.TrimSpace(p.Name),
			nullUint64(p.SharedRoleID, p.SharedWithRole && p.SharedRoleID != 0),
			p.DvrID,
			p.GridPreset,
			string(cameraIDsJSON),
			layoutID,
		)
		return err
	})
	if err != nil {
		return domainmedia.LiveWallLayout{}, err
	}

	return r.getVisibleByID(ctx, layoutID, p.OwnerUserID, p.SharedRoleID)
}

func (r *Repository) Delete(ctx context.Context, layoutID, ownerUserID uint64) (bool, error) {
	var deleted bool
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getLayoutForUpdate(ctx, tx, layoutID)
		if err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil
			}
			return err
		}
		if current.OwnerUserID != ownerUserID {
			return portscommon.ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM live_wall_layouts WHERE id = ?`, layoutID); err != nil {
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

func (r *Repository) getVisibleByID(ctx context.Context, layoutID, userID, roleID uint64) (domainmedia.LiveWallLayout, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, name, owner_user_id, shared_role_id, dvr_id, grid_preset, camera_ids_json, created_at, updated_at
FROM live_wall_layouts
WHERE id = ?
  AND (owner_user_id = ? OR (shared_role_id IS NOT NULL AND shared_role_id = ?))
`, layoutID, userID, roleID)
	return scanLiveWallLayout(row)
}

func getLayoutForUpdate(ctx context.Context, tx *mysqldb.Tx, layoutID uint64) (domainmedia.LiveWallLayout, error) {
	row := tx.QueryRowContext(ctx, `
SELECT
  id, name, owner_user_id, shared_role_id, dvr_id, grid_preset, camera_ids_json, created_at, updated_at
FROM live_wall_layouts
WHERE id = ?
FOR UPDATE
`, layoutID)
	return scanLiveWallLayout(row)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLiveWallLayout(row rowScanner) (domainmedia.LiveWallLayout, error) {
	var (
		item          domainmedia.LiveWallLayout
		sharedRoleID  sql.NullInt64
		cameraIDsJSON string
	)
	if err := row.Scan(
		&item.ID,
		&item.Name,
		&item.OwnerUserID,
		&sharedRoleID,
		&item.DvrID,
		&item.GridPreset,
		&cameraIDsJSON,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainmedia.LiveWallLayout{}, portscommon.ErrNotFound
		}
		return domainmedia.LiveWallLayout{}, err
	}
	if sharedRoleID.Valid {
		item.SharedWithRole = true
		item.SharedRoleID = uint64(sharedRoleID.Int64)
	}
	if err := json.Unmarshal([]byte(cameraIDsJSON), &item.CameraIDs); err != nil {
		return domainmedia.LiveWallLayout{}, err
	}
	return item, nil
}

func nullUint64(value uint64, valid bool) sql.NullInt64 {
	if !valid || value == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(value), Valid: true}
}
