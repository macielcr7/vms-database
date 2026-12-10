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

func (r *Repository) Get(ctx context.Context, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, error) {
	var (
		lockout         domainiam.AuthLoginLockout
		lockedUntilNull sql.NullTime
	)

	err := r.db.QueryRowContext(ctx, `
SELECT username_or_email_norm, ip_address, failures_in_window, lockout_level, window_started_at, last_failed_at, locked_until
FROM auth_login_lockouts
WHERE username_or_email_norm = ? AND ip_address = ?
LIMIT 1
`, usernameOrEmailNorm, ipAddress).Scan(
		&lockout.UsernameOrEmailNorm,
		&lockout.IPAddress,
		&lockout.FailuresInWindow,
		&lockout.LockoutLevel,
		&lockout.WindowStartedAt,
		&lockout.LastFailedAt,
		&lockedUntilNull,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainiam.AuthLoginLockout{}, portscommon.ErrNotFound
		}
		return domainiam.AuthLoginLockout{}, err
	}
	if lockedUntilNull.Valid {
		lockout.LockedUntil = lockedUntilNull.Time.UTC()
	}
	lockout.WindowStartedAt = lockout.WindowStartedAt.UTC()
	lockout.LastFailedAt = lockout.LastFailedAt.UTC()

	return lockout, nil
}

func (r *Repository) RegisterFailure(ctx context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error) {
	for attempt := 0; attempt < 2; attempt++ {
		out, err := r.registerFailure(ctx, p)
		if err != nil && mysqldb.IsDuplicateKeyErr(err) {
			continue
		}
		return out, err
	}
	return portsiam.RegisterLoginFailureOutput{}, errors.New("login lockout retry exhausted")
}

func (r *Repository) registerFailure(ctx context.Context, p portsiam.RegisterLoginFailureParams) (portsiam.RegisterLoginFailureOutput, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}
	defer func() { _ = tx.Rollback() }()

	current, found, err := getForUpdate(ctx, tx, p.UsernameOrEmailNorm, p.IPAddress)
	if err != nil {
		return portsiam.RegisterLoginFailureOutput{}, err
	}

	now := p.Now.UTC()
	next := current
	next.UsernameOrEmailNorm = p.UsernameOrEmailNorm
	next.IPAddress = p.IPAddress

	triggered := false
	if !found {
		next.FailuresInWindow = 1
		next.WindowStartedAt = now
		next.LastFailedAt = now
		next.LockedUntil = time.Time{}
	} else if current.IsLocked(now) {
		if err := tx.Commit(); err != nil {
			return portsiam.RegisterLoginFailureOutput{}, err
		}
		return portsiam.RegisterLoginFailureOutput{Lockout: current, LockoutTriggered: false}, nil
	} else {
		windowUntil := current.WindowStartedAt.Add(time.Duration(p.Policy.WindowSeconds) * time.Second)
		if current.WindowStartedAt.IsZero() || !windowUntil.After(now) {
			next.FailuresInWindow = 1
			next.WindowStartedAt = now
		} else {
			next.FailuresInWindow++
		}
		next.LastFailedAt = now
		next.LockedUntil = time.Time{}
	}

	if next.FailuresInWindow >= p.Policy.Threshold {
		next.LockoutLevel++
		next.FailuresInWindow = 0
		next.WindowStartedAt = now
		next.LastFailedAt = now
		next.LockedUntil = now.Add(progressiveLockoutDuration(next.LockoutLevel, p.Policy))
		triggered = true
	}

	if found {
		if err := updateLockout(ctx, tx, next); err != nil {
			return portsiam.RegisterLoginFailureOutput{}, err
		}
	} else {
		if err := insertLockout(ctx, tx, next); err != nil {
			return portsiam.RegisterLoginFailureOutput{}, err
		}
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

func getForUpdate(ctx context.Context, tx *mysqldb.Tx, usernameOrEmailNorm, ipAddress string) (domainiam.AuthLoginLockout, bool, error) {
	var (
		lockout         domainiam.AuthLoginLockout
		lockedUntilNull sql.NullTime
	)

	err := tx.QueryRowContext(ctx, `
SELECT username_or_email_norm, ip_address, failures_in_window, lockout_level, window_started_at, last_failed_at, locked_until
FROM auth_login_lockouts
WHERE username_or_email_norm = ? AND ip_address = ?
FOR UPDATE
`, usernameOrEmailNorm, ipAddress).Scan(
		&lockout.UsernameOrEmailNorm,
		&lockout.IPAddress,
		&lockout.FailuresInWindow,
		&lockout.LockoutLevel,
		&lockout.WindowStartedAt,
		&lockout.LastFailedAt,
		&lockedUntilNull,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainiam.AuthLoginLockout{}, false, nil
		}
		return domainiam.AuthLoginLockout{}, false, err
	}

	if lockedUntilNull.Valid {
		lockout.LockedUntil = lockedUntilNull.Time.UTC()
	}
	lockout.WindowStartedAt = lockout.WindowStartedAt.UTC()
	lockout.LastFailedAt = lockout.LastFailedAt.UTC()
	return lockout, true, nil
}

func insertLockout(ctx context.Context, tx *mysqldb.Tx, lockout domainiam.AuthLoginLockout) error {
	_, err := tx.ExecContext(ctx, `
INSERT INTO auth_login_lockouts (
  username_or_email_norm,
  ip_address,
  failures_in_window,
  lockout_level,
  window_started_at,
  last_failed_at,
  locked_until
) VALUES (?, ?, ?, ?, ?, ?, ?)
`,
		lockout.UsernameOrEmailNorm,
		lockout.IPAddress,
		lockout.FailuresInWindow,
		lockout.LockoutLevel,
		lockout.WindowStartedAt.UTC(),
		lockout.LastFailedAt.UTC(),
		nullTime(lockout.LockedUntil),
	)
	return err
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
