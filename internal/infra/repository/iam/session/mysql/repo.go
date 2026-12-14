package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("iam_session")}
}

func (r *Repository) Create(ctx context.Context, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress string, userAgent string) (uint64, error) {
	var sessionID uint64
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var generation uint64
		var active bool
		err := tx.QueryRowContext(ctx, "SELECT auth_generation, COALESCE(status = 'active', FALSE) FROM users WHERE id = ? FOR UPDATE", userID).
			Scan(&generation, &active)
		if errors.Is(err, sql.ErrNoRows) {
			return portsiam.ErrSessionAuthorizationChanged
		}
		if err != nil {
			return err
		}
		if !active || (authGeneration != 0 && generation != authGeneration) {
			return portsiam.ErrSessionAuthorizationChanged
		}

		res, err := tx.ExecContext(ctx, `
INSERT INTO user_sessions (
  user_id, refresh_token_hash, ip_address, user_agent, is_active, last_activity, expires_at
) VALUES (?, ?, ?, ?, TRUE, CURRENT_TIMESTAMP, ?)
`,
			userID,
			refreshTokenHash,
			sql.NullString{String: ipAddress, Valid: strings.TrimSpace(ipAddress) != ""},
			sql.NullString{String: userAgent, Valid: strings.TrimSpace(userAgent) != ""},
			expiresAt.UTC(),
		)
		if err != nil {
			if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
				return portscommon.ErrConflict
			}
			return err
		}
		id, err := res.LastInsertId()
		sessionID = uint64(id)
		return err
	})
	if err != nil {
		return 0, err
	}
	return sessionID, nil
}

const selectSession = `
SELECT s.id, s.user_id, u.role_id, COALESCE(u.condominium_id, 0) AS condominium_id, s.refresh_token_hash,
       s.is_active, s.expires_at, COALESCE(u.force_password_change, FALSE) AS force_password_change
FROM user_sessions s
JOIN users u ON u.id = s.user_id AND u.status = 'active'
`

func (r *Repository) GetByID(ctx context.Context, sessionID uint64) (iam.UserSession, error) {
	return r.getSession(ctx, selectSession+"WHERE s.id = ? LIMIT 1", sessionID)
}

func (r *Repository) GetByRefreshTokenHash(ctx context.Context, refreshTokenHash string) (iam.UserSession, error) {
	return r.getSession(ctx, selectSession+"WHERE s.refresh_token_hash = ? LIMIT 1", refreshTokenHash)
}

func (r *Repository) getSession(ctx context.Context, query string, key any) (iam.UserSession, error) {
	var out iam.UserSession
	var isActive sql.NullBool
	err := r.db.QueryRowContext(ctx, query, key).Scan(
		&out.ID, &out.UserID, &out.RoleID, &out.CondominiumID, &out.RefreshTokenHash,
		&isActive, &out.ExpiresAt, &out.ForcePasswordChange,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.UserSession{}, portscommon.ErrNotFound
		}
		return iam.UserSession{}, err
	}
	out.IsActive = isActive.Valid && isActive.Bool
	return out, nil
}

const updateSessionRefresh = `
UPDATE user_sessions
SET refresh_token_hash = ?,
    expires_at = ?,
    last_activity = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND is_active = TRUE
`

func (r *Repository) RotateRefreshToken(ctx context.Context, sessionID uint64, refreshTokenHash string, expiresAt time.Time) (bool, error) {
	return r.rotateRefreshToken(ctx, updateSessionRefresh, refreshTokenHash, expiresAt.UTC(), sessionID)
}

func (r *Repository) RotateRefreshTokenIfCurrent(ctx context.Context, sessionID uint64, expectedHash, refreshTokenHash string, expiresAt time.Time) (bool, error) {
	return r.rotateRefreshToken(ctx, updateSessionRefresh+`
  AND refresh_token_hash = ?
  AND expires_at > CURRENT_TIMESTAMP
`, refreshTokenHash, expiresAt.UTC(), sessionID, expectedHash)
}

func (r *Repository) rotateRefreshToken(ctx context.Context, query string, args ...any) (bool, error) {
	res, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		if isDuplicateKeyErr(err) || mysqldb.IsDuplicateKeyErr(err) {
			return false, portscommon.ErrConflict
		}
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) LogoutSession(ctx context.Context, sessionID uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
UPDATE user_sessions
SET is_active = FALSE, updated_at = CURRENT_TIMESTAMP
WHERE id = ? AND is_active = TRUE
`, sessionID)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *Repository) LogoutUserSessions(ctx context.Context, userID uint64) (uint64, error) {
	var affected int64
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE users SET auth_generation = auth_generation + 1 WHERE id = ?", userID); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
UPDATE user_sessions
SET is_active = FALSE, updated_at = CURRENT_TIMESTAMP
WHERE user_id = ? AND is_active = TRUE
`, userID)
		if err != nil {
			return err
		}
		affected, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return 0, err
	}
	return uint64(affected), nil
}

var _ portsiam.SessionRepository = (*Repository)(nil)
