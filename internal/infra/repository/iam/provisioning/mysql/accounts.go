// Package mysql provisions only the reserved first administrator and audits
// installations upgraded from migrations which used to install demo users.
package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUnsafe   = errors.New("production requires a provisioned administrator and no active demo password hashes; run accounts audit")
	ErrConflict = errors.New("account does not match a reserved slot or a verified demo identity; no changes made")
)

// Fingerprints refer to the exact legacy fixture, never to user-supplied
// credentials. Matching a username or a role alone must never disable a user.
const legacyDigest = "384acf159c948e6bbbcfe9f66ab013aefa20534db6c147e8a4e523eff1407405"

var identities = map[uint64]string{
	1: "4be239a2d174168b5c780c482a6c263c304a36315350c789807e37496094a09d",
	2: "57a70ef0966854a73042b60ada5601269191e70912bbffa0f3a8274ae52cb4bc",
	3: "3d5b41e8a9ee052f3363030b5df261b10a5e2b4d872dcee8a5eaf109d344ee87",
}

type Report struct {
	Administrators int  `json:"active_administrators"`
	Demo           int  `json:"active_demo_hashes"`
	Unprovisioned  bool `json:"reserved_slot"`
}

func (r Report) Check() error {
	if r.Administrators == 0 || r.Demo != 0 {
		return ErrUnsafe
	}
	return nil
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func Audit(ctx context.Context, db queryer) (Report, error) {
	return auditWithLegacyDigest(ctx, db, legacyDigest)
}

func auditWithLegacyDigest(ctx context.Context, db queryer, digest string) (Report, error) {
	var r Report
	err := db.QueryRowContext(ctx, `
 SELECT
   COUNT(CASE WHEN u.role_id=1 AND u.condominium_id IS NULL AND u.status='active'
     AND r.status='active' AND u.password_hash LIKE '$2%' AND LENGTH(u.password_hash)=60
     AND SHA2(u.password_hash,256)<>? THEN 1 END),
   COUNT(CASE WHEN u.status='active' AND SHA2(u.password_hash,256)=? THEN 1 END),
   COUNT(CASE WHEN u.id=1 AND u.status='inactive' AND u.username='__vms_unprovisioned__'
     AND u.password_hash='!' THEN 1 END)
 FROM users u JOIN roles r ON u.role_id=r.id`, digest, digest).Scan(&r.Administrators, &r.Demo, &r.Unprovisioned)
	return r, err
}

type Admin struct {
	Username, Email string
	Password        []byte
}

type account struct {
	id, role                      uint64
	username, email, hash, status string
	scoped                        bool
}

func (a account) reserved() bool {
	return a.id == 1 && a.role == 1 && !a.scoped && a.username == "__vms_unprovisioned__" && a.email == "unprovisioned@example.invalid" && a.hash == "!" && a.status == "inactive"
}
func (a account) legacy(digest string, identityDigests map[uint64]string) bool {
	return !a.scoped && a.status == "active" && (a.role != 1 || a.id == 1) && fmt.Sprintf("%x", sha256.Sum256([]byte(a.hash))) == digest && fmt.Sprintf("%x", sha256.Sum256([]byte(a.username+"|"+a.email))) == identityDigests[a.role]
}

// Provision is explicit and atomic. A rerun on a real account cannot reset its
// password. Without a new admin, retireDemo requires another global admin.
func Provision(ctx context.Context, db *sql.DB, admin *Admin, retireDemo bool) error {
	return provisionWithLegacyPolicy(ctx, db, admin, retireDemo, legacyDigest, identities)
}

// provisionWithLegacyPolicy uses the same checks for production and synthetic fixtures.
func provisionWithLegacyPolicy(ctx context.Context, db *sql.DB, admin *Admin, retireDemo bool, digest string, identityDigests map[uint64]string) error {
	var hash []byte
	if admin != nil {
		if len(admin.Password) < 16 || len(admin.Password) > 72 {
			return errors.New("expected 16-72 password bytes")
		}
		var err error
		hash, err = bcrypt.GenerateFromPassword(admin.Password, 12)
		if err != nil {
			return err
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id,role_id,username,email,password_hash,COALESCE(status,''),condominium_id IS NOT NULL
 FROM users WHERE id=1 OR (status='active' AND SHA2(password_hash,256)=?) ORDER BY id FOR UPDATE`, digest)
	if err != nil {
		return err
	}
	defer rows.Close()
	var candidates []account
	for rows.Next() {
		var a account
		if err := rows.Scan(&a.id, &a.role, &a.username, &a.email, &a.hash, &a.status, &a.scoped); err != nil {
			return err
		}
		candidates = append(candidates, a)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Public migrations leave an empty users table. Lock the empty range and
	// create the first administrator only on an explicit initialization request.
	if admin != nil && len(candidates) == 0 {
		var existingID uint64
		err := tx.QueryRowContext(ctx, "SELECT id FROM users ORDER BY id LIMIT 1 FOR UPDATE").Scan(&existingID)
		if err == nil {
			return ErrConflict
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO users
 (id,username,email,password_hash,full_name,role_id,status,force_password_change,password_changed_at,auth_generation)
 VALUES (1,?,?,?,?,1,'active',TRUE,UTC_TIMESTAMP(),1)`, admin.Username, admin.Email, hash, admin.Username)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO user_activity_log (user_id,action,resource_type,resource_id) VALUES (NULL,?,'user',?)", "bootstrap.admin_provisioned", uint64(1)); err != nil {
			return err
		}
		report, err := auditWithLegacyDigest(ctx, tx, digest)
		if err != nil {
			return err
		}
		if err := report.Check(); err != nil {
			return err
		}
		return tx.Commit()
	}
	if admin != nil && (len(candidates) == 0 || candidates[0].id != 1) {
		return ErrConflict
	}
	for _, a := range candidates {
		action := "bootstrap.demo_retired"
		if a.id == 1 && admin != nil {
			if !a.reserved() && !(retireDemo && a.legacy(digest, identityDigests) && a.role == 1) {
				return ErrConflict
			}
			_, err = tx.ExecContext(ctx, `UPDATE users SET username=?,email=?,password_hash=?,full_name=?,department=NULL,status='active',
 force_password_change=TRUE,password_changed_at=UTC_TIMESTAMP(),auth_generation=auth_generation+1 WHERE id=1`, admin.Username, admin.Email, hash, admin.Username)
			action = "bootstrap.admin_provisioned"
		} else if retireDemo && a.legacy(digest, identityDigests) {
			_, err = tx.ExecContext(ctx, `UPDATE users SET status='inactive',password_hash='!',auth_generation=auth_generation+1 WHERE id=?`, a.id)
		} else {
			continue
		}
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE user_sessions SET is_active=FALSE WHERE user_id=? AND is_active=TRUE", a.id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO user_activity_log (user_id,action,resource_type,resource_id) VALUES (NULL,?,'user',?)", action, a.id); err != nil {
			return err
		}
	}
	report, err := auditWithLegacyDigest(ctx, tx, digest)
	if err != nil {
		return err
	}
	if err = report.Check(); err != nil {
		return err
	}
	return tx.Commit()
}
