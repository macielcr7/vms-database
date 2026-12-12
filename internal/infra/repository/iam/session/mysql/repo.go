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

func (r *Repository) Create(ctx context.Context, userID uint64, refreshTokenHash string, expiresAt time.Time, ipAddress string, userAgent string) (uint64, error) {
	res, err := r.db.ExecContext(ctx, `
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
			return 0, portscommon.ErrConflict
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return uint64(id), nil
}

func (r *Repository) GetByID(ctx context.Context, sessionID uint64) (iam.UserSession, error) {
	var (
		id            uint64
		userID        uint64
		roleID        uint64
		condominiumID sql.NullInt64
		hash          string
		isActive      sql.NullBool
		expiresAt     time.Time
	)

	err := r.db.QueryRowContext(ctx, `
SELECT s.id, s.user_id, u.role_id, COALESCE(u.condominium_id, 0) AS condominium_id, s.refresh_token_hash, s.is_active, s.expires_at
FROM user_sessions s
JOIN users u ON u.id = s.user_id
WHERE s.id = ?
LIMIT 1
`, sessionID).Scan(&id, &userID, &roleID, &condominiumID, &hash, &isActive, &expiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.UserSession{}, portscommon.ErrNotFound
		}
		return iam.UserSession{}, err
	}

	out := iam.UserSession{
		ID:               id,
		UserID:           userID,
		RoleID:           roleID,
		RefreshTokenHash: hash,
		ExpiresAt:        expiresAt,
	}
	if condominiumID.Valid {
		out.CondominiumID = uint64(condominiumID.Int64)
	}
	if isActive.Valid {
		out.IsActive = isActive.Bool
	}
	return out, nil
}

func (r *Repository) GetByRefreshTokenHash(ctx context.Context, refreshTokenHash string) (iam.UserSession, error) {
	var (
		id            uint64
		userID        uint64
		roleID        uint64
		condominiumID sql.NullInt64
		hash          string
		isActive      sql.NullBool
		expiresAt     time.Time
	)

	err := r.db.QueryRowContext(ctx, `
SELECT s.id, s.user_id, u.role_id, COALESCE(u.condominium_id, 0) AS condominium_id, s.refresh_token_hash, s.is_active, s.expires_at
FROM user_sessions s
JOIN users u ON u.id = s.user_id
WHERE s.refresh_token_hash = ?
LIMIT 1
`, refreshTokenHash).Scan(&id, &userID, &roleID, &condominiumID, &hash, &isActive, &expiresAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return iam.UserSession{}, portscommon.ErrNotFound
		}
		return iam.UserSession{}, err
	}

	out := iam.UserSession{
		ID:               id,
		UserID:           userID,
		RoleID:           roleID,
		RefreshTokenHash: hash,
		ExpiresAt:        expiresAt,
	}
	if condominiumID.Valid {
		out.CondominiumID = uint64(condominiumID.Int64)
	}
	if isActive.Valid {
		out.IsActive = isActive.Bool
	}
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
	res, err := r.db.ExecContext(ctx, `
UPDATE user_sessions
SET is_active = FALSE, updated_at = CURRENT_TIMESTAMP
WHERE user_id = ? AND is_active = TRUE
`, userID)
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	return uint64(affected), nil
}

var _ portsiam.SessionRepository = (*Repository)(nil)
