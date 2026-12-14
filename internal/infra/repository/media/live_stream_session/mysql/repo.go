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
	return &Repository{db: db.WithRepository("media_live_stream_session")}
}

func (r *Repository) Create(ctx context.Context, p portsmedia.LiveStreamSessionCreateParams) (media.LiveStreamSession, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO live_stream_sessions (
  dvr_id, camera_id, user_id, stream_id, expires_at
) VALUES (
  ?, ?, ?, ?, ?
)
`,
		p.DvrID,
		p.CameraID,
		sql.NullInt64{Int64: int64(p.UserID), Valid: p.UserID != 0},
		nullString(p.StreamID),
		p.ExpiresAt.UTC(),
	)
	if err != nil {
		return media.LiveStreamSession{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return media.LiveStreamSession{}, err
	}

	return r.getByID(ctx, uint64(id))
}

func (r *Repository) List(ctx context.Context, filter portsmedia.LiveStreamSessionListFilter, p portscommon.Pagination, now time.Time) ([]media.LiveStreamSession, uint64, error) {
	p = normalizePagination(p)
	offset, limit := offsetLimit(p)

	var totalI64 int64
	if err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM live_stream_sessions s
JOIN dvrs d ON d.id = s.dvr_id
WHERE (? = 0 OR dvr_id = ?)
  AND (? = 0 OR camera_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = FALSE OR (s.stopped_at IS NULL AND s.expires_at > ?))
`,
		filter.DvrID,
		filter.DvrID,
		filter.CameraID,
		filter.CameraID,
		filter.CondominiumID,
		filter.CondominiumID,
		filter.OnlyActive,
		now.UTC(),
	).Scan(&totalI64); err != nil {
		return nil, 0, err
	}

	orderBy := "s.expires_at DESC, s.id DESC"
	rows, err := r.db.QueryContext(ctx, fmt.Sprintf(`
SELECT
  s.id, s.dvr_id, s.camera_id, s.user_id, s.stream_id,
  s.requested_stream_type, s.effective_stream_type, s.stream_switch_reason, s.stream_switched_at,
  s.expires_at, s.created_at, s.updated_at,
  COALESCE(d.condominium_id, 0) AS condominium_id
FROM live_stream_sessions s
JOIN dvrs d ON d.id = s.dvr_id
WHERE (? = 0 OR dvr_id = ?)
  AND (? = 0 OR camera_id = ?)
  AND (? = 0 OR d.condominium_id = ?)
  AND (? = FALSE OR (s.stopped_at IS NULL AND s.expires_at > ?))
ORDER BY %s
LIMIT ? OFFSET ?
`, orderBy),
		filter.DvrID,
		filter.DvrID,
		filter.CameraID,
		filter.CameraID,
		filter.CondominiumID,
		filter.CondominiumID,
		filter.OnlyActive,
		now.UTC(),
		limit,
		offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]media.LiveStreamSession, 0)
	for rows.Next() {
		item, scanErr := scanLiveStreamSession(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, uint64(totalI64), nil
}

func (r *Repository) Get(ctx context.Context, sessionID uint64) (media.LiveStreamSession, error) {
	return r.getByID(ctx, sessionID)
}

func (r *Repository) Renew(ctx context.Context, sessionID uint64, p portsmedia.LiveStreamSessionRenewParams) (media.LiveStreamSession, error) {
	var renewed media.LiveStreamSession
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getByIDForUpdate(ctx, tx, sessionID)
		if err != nil {
			return err
		}
		now, err := activeSessionTime(ctx, tx, current)
		if err != nil {
			return err
		}

		streamID := current.StreamID
		if p.StreamID != nil {
			streamID = strings.TrimSpace(*p.StreamID)
		}

		expiresAt := now.Add(time.Duration(p.TTLSeconds) * time.Second)
		if _, err := tx.ExecContext(ctx, `
UPDATE live_stream_sessions
SET stream_id = ?, expires_at = ?, updated_at = ?
WHERE id = ?
`,
			nullString(streamID),
			expiresAt,
			now,
			sessionID,
		); err != nil {
			return err
		}

		current.StreamID = streamID
		current.ExpiresAt = expiresAt
		current.UpdatedAt = now
		renewed = current
		return nil
	})
	if err != nil {
		return media.LiveStreamSession{}, err
	}

	return renewed, nil
}

func (r *Repository) UpdateStreamState(ctx context.Context, sessionID uint64, p portsmedia.LiveStreamSessionStreamStateParams) (media.LiveStreamSession, error) {
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		current, err := getByIDForUpdate(ctx, tx, sessionID)
		if err != nil {
			return err
		}
		if _, err := activeSessionTime(ctx, tx, current); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
UPDATE live_stream_sessions
SET requested_stream_type = ?,
    effective_stream_type = ?,
    stream_switch_reason = ?,
    stream_switched_at = ?,
    updated_at = UTC_TIMESTAMP()
WHERE id = ?
`,
			nullString(p.RequestedStreamType),
			nullString(p.EffectiveStreamType),
			nullString(p.Reason),
			nullTime(p.SwitchedAt),
			sessionID,
		); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return media.LiveStreamSession{}, err
	}

	return r.getByID(ctx, sessionID)
}

func activeSessionTime(ctx context.Context, tx *mysqldb.Tx, item media.LiveStreamSession) (time.Time, error) {
	// Evaluate the database clock after locking the row. MySQL fixes UTC_TIMESTAMP
	// at statement start, which can precede a locking read by the entire lock wait.
	// Read the stop marker from the locked row, independent of the DVR read view.
	var now time.Time
	var stopped bool
	if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(), stopped_at IS NOT NULL FROM live_stream_sessions WHERE id = ? FOR UPDATE`, item.ID).Scan(&now, &stopped); err != nil {
		return time.Time{}, err
	}
	if stopped || !item.ExpiresAt.After(now) {
		return time.Time{}, portscommon.ErrNotFound
	}
	return now.UTC(), nil
}

func (r *Repository) Delete(ctx context.Context, sessionID uint64) (portsmedia.DeleteLiveStreamSessionOutput, error) {
	var out portsmedia.DeleteLiveStreamSessionOutput

	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		item, err := getByIDForUpdate(ctx, tx, sessionID)
		if err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil
			}
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM live_stream_sessions WHERE id = ?`, sessionID); err != nil {
			return err
		}

		out.Deleted = true
		out.Session = item
		return nil
	})
	if err != nil {
		return portsmedia.DeleteLiveStreamSessionOutput{}, err
	}

	return out, nil
}

// Expire retains the session as a durable producer-stop marker.
func (r *Repository) Expire(ctx context.Context, sessionID uint64) (portsmedia.DeleteLiveStreamSessionOutput, error) {
	current, err := r.getByID(ctx, sessionID)
	if errors.Is(err, portscommon.ErrNotFound) {
		return portsmedia.DeleteLiveStreamSessionOutput{}, nil
	}
	if err != nil {
		return portsmedia.DeleteLiveStreamSessionOutput{}, err
	}
	var out portsmedia.DeleteLiveStreamSessionOutput
	err = mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var cameraID uint64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM cameras WHERE id = ? FOR UPDATE`, current.CameraID).Scan(&cameraID); err != nil {
			return err
		}
		item, err := getByIDForUpdate(ctx, tx, sessionID)
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		// expires_at is TIMESTAMP(0). A fractional assignment can round up and
		// leave a session active briefly after an explicit stop.
		if _, err := tx.ExecContext(ctx, `UPDATE live_stream_sessions SET stopped_at = COALESCE(stopped_at, UTC_TIMESTAMP()), expires_at = LEAST(expires_at, UTC_TIMESTAMP()), updated_at = UTC_TIMESTAMP() WHERE id = ?`, sessionID); err != nil {
			return err
		}
		out.Deleted = true
		out.Session = item
		return nil
	})
	if err != nil {
		return portsmedia.DeleteLiveStreamSessionOutput{}, err
	}
	return out, nil
}

// DeleteExpired removes a session only if its database expiry still holds while locked.
func (r *Repository) DeleteExpired(ctx context.Context, sessionID uint64) (portsmedia.DeleteLiveStreamSessionOutput, error) {
	var out portsmedia.DeleteLiveStreamSessionOutput
	current, err := r.getByID(ctx, sessionID)
	if errors.Is(err, portscommon.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	err = mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var cameraID uint64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM cameras WHERE id = ? FOR UPDATE`, current.CameraID).Scan(&cameraID); err != nil {
			return err
		}
		item, err := getByIDForUpdate(ctx, tx, sessionID)
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM live_stream_sessions WHERE id = ? AND expires_at <= UTC_TIMESTAMP(6)`, sessionID)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			out.Deleted = true
			out.Session = item
		}
		return nil
	})
	if err != nil {
		return portsmedia.DeleteLiveStreamSessionOutput{}, err
	}
	return out, nil
}

// DeferExpired rotates an expired session without changing its expiry or deleting it.
func (r *Repository) DeferExpired(ctx context.Context, sessionID uint64) (bool, uint32, error) {
	current, err := r.getByID(ctx, sessionID)
	if errors.Is(err, portscommon.ErrNotFound) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	var deferred bool
	var pruned uint32
	err = mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var cameraID uint64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM cameras WHERE id = ? FOR UPDATE`, current.CameraID).Scan(&cameraID); err != nil {
			return err
		}
		// Lock the marker until commit, including against a concurrent conditional delete.
		var marker sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(id) FROM live_stream_sessions WHERE camera_id = ? AND expires_at <= UTC_TIMESTAMP(6)`, cameraID).Scan(&marker); err != nil {
			return err
		}
		if !marker.Valid {
			return nil
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM live_stream_sessions WHERE camera_id = ? AND expires_at <= UTC_TIMESTAMP(6) AND id <> ? LIMIT 100`, cameraID, marker.Int64)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		pruned = uint32(count)
		result, err = tx.ExecContext(ctx, `UPDATE live_stream_sessions SET updated_at = UTC_TIMESTAMP() WHERE id = ? AND expires_at <= UTC_TIMESTAMP(6)`, marker.Int64)
		if err != nil {
			return err
		}
		count, err = result.RowsAffected()
		if err != nil {
			return err
		}
		deferred = count != 0
		return nil
	})
	return deferred, pruned, err
}

func (r *Repository) CountActiveByCamera(ctx context.Context, cameraID uint64, now time.Time) (uint32, error) {
	var count uint32
	if err := r.db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM live_stream_sessions
WHERE camera_id = ?
  AND stopped_at IS NULL
  AND expires_at > ?
`, cameraID, now.UTC()).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// IsActive verifies the session against the database clock.
func (r *Repository) IsActive(ctx context.Context, sessionID, cameraID uint64) (bool, error) {
	var active bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM live_stream_sessions WHERE id = ? AND camera_id = ? AND stopped_at IS NULL AND expires_at > UTC_TIMESTAMP(6))`, sessionID, cameraID).Scan(&active)
	return active, err
}

func (r *Repository) ListExpired(ctx context.Context, now time.Time, condominiumID uint64, limit uint32) ([]media.LiveStreamSession, error) {
	query := `
SELECT
  s.id, s.dvr_id, s.camera_id, s.user_id, s.stream_id,
  s.requested_stream_type, s.effective_stream_type, s.stream_switch_reason, s.stream_switched_at,
  s.expires_at, s.created_at, s.updated_at,
  COALESCE(d.condominium_id, 0) AS condominium_id
FROM live_stream_sessions s
JOIN dvrs d ON d.id = s.dvr_id
WHERE s.expires_at <= ?
`
	args := []any{now.UTC()}
	if condominiumID != 0 {
		query += "AND d.condominium_id = ?\n"
		args = append(args, condominiumID)
	}
	query += "ORDER BY s.updated_at ASC, s.id ASC\nLIMIT ?"
	args = append(args, portscommon.NormalizeBatchLimit(limit, portsmedia.MaxExpiredLiveStreamSessions))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]media.LiveStreamSession, 0)
	for rows.Next() {
		item, scanErr := scanLiveStreamSession(rows)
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

func (r *Repository) getByID(ctx context.Context, sessionID uint64) (media.LiveStreamSession, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  s.id, s.dvr_id, s.camera_id, s.user_id, s.stream_id,
  s.requested_stream_type, s.effective_stream_type, s.stream_switch_reason, s.stream_switched_at,
  s.expires_at, s.created_at, s.updated_at,
  COALESCE(d.condominium_id, 0) AS condominium_id
FROM live_stream_sessions s
JOIN dvrs d ON d.id = s.dvr_id
WHERE s.id = ?
`, sessionID)
	return scanLiveStreamSession(row)
}

func getByIDForUpdate(ctx context.Context, tx *mysqldb.Tx, sessionID uint64) (media.LiveStreamSession, error) {
	// The DVR supplies the condominium. Mutations serialize on the session,
	// and camera-wide cleanup takes its own camera lock.
	row := tx.QueryRowContext(ctx, `
SELECT
  s.id, s.dvr_id, s.camera_id, s.user_id, s.stream_id,
  s.requested_stream_type, s.effective_stream_type, s.stream_switch_reason, s.stream_switched_at,
  s.expires_at, s.created_at, s.updated_at,
  COALESCE(d.condominium_id, 0) AS condominium_id
FROM live_stream_sessions s
JOIN dvrs d ON d.id = s.dvr_id
WHERE s.id = ?
FOR UPDATE OF s
`, sessionID)
	return scanLiveStreamSession(row)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanLiveStreamSession(row rowScanner) (media.LiveStreamSession, error) {
	var (
		item          media.LiveStreamSession
		userID        sql.NullInt64
		streamID      sql.NullString
		requested     sql.NullString
		effective     sql.NullString
		reason        sql.NullString
		switchedAt    sql.NullTime
		condominiumID uint64
	)

	err := row.Scan(
		&item.ID,
		&item.DvrID,
		&item.CameraID,
		&userID,
		&streamID,
		&requested,
		&effective,
		&reason,
		&switchedAt,
		&item.ExpiresAt,
		&item.CreatedAt,
		&item.UpdatedAt,
		&condominiumID,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return media.LiveStreamSession{}, portscommon.ErrNotFound
		}
		return media.LiveStreamSession{}, err
	}

	if userID.Valid {
		item.UserID = uint64(userID.Int64)
	}
	if streamID.Valid {
		item.StreamID = streamID.String
	}
	if requested.Valid {
		item.RequestedStreamType = requested.String
	}
	if effective.Valid {
		item.EffectiveStreamType = effective.String
	}
	if reason.Valid {
		item.StreamSwitchReason = reason.String
	}
	if switchedAt.Valid {
		item.StreamSwitchedAt = switchedAt.Time.UTC()
	}
	item.CondominiumID = condominiumID

	return item, nil
}

func nullString(value string) sql.NullString {
	value = strings.TrimSpace(value)
	return sql.NullString{String: value, Valid: value != ""}
}

func nullTime(value time.Time) sql.NullTime {
	if value.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: value.UTC(), Valid: true}
}

func normalizePagination(p portscommon.Pagination) portscommon.Pagination {
	p.Page = portscommon.NormalizePage(p.Page)
	p.PerPage = portscommon.NormalizePerPage(p.PerPage)
	return p
}

func offsetLimit(p portscommon.Pagination) (offset int, limit int) {
	limit = p.PerPage
	offset = (p.Page - 1) * p.PerPage
	return offset, limit
}

var _ portsmedia.LiveStreamSessionRepository = (*Repository)(nil)
