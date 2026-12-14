package mysql

import (
	"context"
	"database/sql"
	"errors"
	"time"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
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
	return &Repository{db: db.WithRepository("iam_login_lockout")}
}

const selectLockout = `
SELECT username_or_email_norm, ip_address, failures_in_window, lockout_level, window_started_at, last_failed_at, locked_until
FROM auth_login_lockouts
WHERE username_or_email_norm = ? AND ip_address = ?
`

func (r *Repository) Get(ctx context.Context, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, error) {
	return scanLockout(r.db.QueryRowContext(ctx, selectLockout, usernameOrEmailNorm, ipAddress))
}

func (r *Repository) RegisterFailure(ctx context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}
	defer func() { _ = tx.Rollback() }()

	now := p.Now.UTC()
	// Take the primary-key lock before reading. A locking read for an absent
	// row can otherwise leave competing inserts holding the same gap lock.
	if _, err := tx.ExecContext(ctx, `
INSERT INTO auth_login_lockouts (
  username_or_email_norm, ip_address, window_started_at, last_failed_at
) VALUES (?, ?, ?, ?)
ON DUPLICATE KEY UPDATE failures_in_window = auth_login_lockouts.failures_in_window
`, p.UsernameOrEmailNorm, p.IPAddress, now, now); err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}
	current, err := scanLockout(tx.QueryRowContext(ctx, selectLockout+"FOR UPDATE", p.UsernameOrEmailNorm, p.IPAddress))
	if err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}
	if current.IsLocked(now) {
		if err := tx.Commit(); err != nil {
			return portsiam.RegisterLoginFailureOutput{}, err
		}
		return portsiam.RegisterLoginFailureOutput{Lockout: current}, nil
	}

	next := current
	next.UsernameOrEmailNorm = p.UsernameOrEmailNorm
	next.IPAddress = p.IPAddress
	windowUntil := current.WindowStartedAt.Add(time.Duration(p.Policy.WindowSeconds) * time.Second)
	// The row created by the upsert starts without any failure history.
	firstFailure := current.FailuresInWindow == 0 && current.LockoutLevel == 0 && current.LockedUntil.IsZero()
	if firstFailure || current.WindowStartedAt.IsZero() || !windowUntil.After(now) {
		next.FailuresInWindow = 1
		next.WindowStartedAt = now
	} else {
		next.FailuresInWindow++
	}
	next.LastFailedAt = now
	next.LockedUntil = time.Time{}

	triggered := next.FailuresInWindow >= p.Policy.Threshold
	if triggered {
		next.LockoutLevel++
		next.FailuresInWindow = 0
		next.WindowStartedAt = now
		next.LockedUntil = now.Add(progressiveLockoutDuration(next.LockoutLevel, p.Policy))
	}

	if err := updateLockout(ctx, tx, next); err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}
	if err := tx.Commit(); err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}
	return portsiam.RegisterLoginFailureOutput{
		Lockout:          next,
		LockoutTriggered: triggered,
	}, nil
}

func (r *Repository) Clear(ctx context.Context, usernameOrEmailNorm, ipAddress string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
DELETE FROM auth_login_lockouts
WHERE username_or_email_norm = ? AND ip_address = ?
`, usernameOrEmailNorm, ipAddress)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func scanLockout(row mysqldb.RowScanner) (domainiam.AuthLoginLockout, error) {
	var (
		lockout         domainiam.AuthLoginLockout
		lockedUntilNull sql.NullTime
	)

	err := row.Scan(
		&lockout.UsernameOrEmailNorm,
		&lockout.IPAddress,
		&lockout.FailuresInWindow,
		&lockout.LockoutLevel,
		&lockout.WindowStartedAt,
		&lockout.LastFailedAt,
		&lockedUntilNull,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domainiam.AuthLoginLockout{}, portscommon.ErrNotFound
	}
	if err != nil {
		return domainiam.AuthLoginLockout{}, err
	}
	if lockedUntilNull.Valid {
		lockout.LockedUntil = lockedUntilNull.Time.UTC()
	}
	lockout.WindowStartedAt = lockout.WindowStartedAt.UTC()
	lockout.LastFailedAt = lockout.LastFailedAt.UTC()
	return lockout, nil
}

func updateLockout(ctx context.Context, tx *mysqldb.Tx, lockout domainiam.AuthLoginLockout) error {
	_, err := tx.ExecContext(ctx, `
UPDATE auth_login_lockouts
SET failures_in_window = ?,
    lockout_level = ?,
    window_started_at = ?,
    last_failed_at = ?,
    locked_until = ?,
    updated_at = CURRENT_TIMESTAMP(6)
WHERE username_or_email_norm = ? AND ip_address = ?
`,
		lockout.FailuresInWindow,
		lockout.LockoutLevel,
		lockout.WindowStartedAt.UTC(),
		lockout.LastFailedAt.UTC(),
		nullTime(lockout.LockedUntil),
		lockout.UsernameOrEmailNorm,
		lockout.IPAddress,
	)
	return err
}

func progressiveLockoutDuration(level uint32, policy portsiam.LoginLockoutPolicy) time.Duration {
	if level == 0 {
		level = 1
	}

	seconds := uint64(policy.BaseLockoutSeconds)
	for step := uint32(1); step < level; step++ {
		seconds *= 2
		if seconds >= uint64(policy.MaxLockoutSeconds) {
			seconds = uint64(policy.MaxLockoutSeconds)
			break
		}
	}
	if seconds > uint64(policy.MaxLockoutSeconds) {
		seconds = uint64(policy.MaxLockoutSeconds)
	}
	return time.Duration(seconds) * time.Second
}

func nullTime(t time.Time) sql.NullTime {
	return sql.NullTime{Time: t.UTC(), Valid: !t.IsZero()}
}

var _ portsiam.LoginLockoutRepository = (*Repository)(nil)
