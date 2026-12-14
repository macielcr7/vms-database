//go:build integration

package mysql

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

// Only run on a freshly migrated disposable schema. Never delete existing users.
func TestProvisioning(t *testing.T) {
	dsn := os.Getenv("VMS_PROVISIONING_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable schema with migrations and no fixtures")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal("cannot open disposable database")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	require := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	get := func(q string) string { t.Helper(); var v string; require(db.QueryRow(q).Scan(&v)); return v }
	// The legacy identity fixture is wholly synthetic and is never installed by a migration.
	var fixtureEntropy [16]byte
	_, err = rand.Read(fixtureEntropy[:])
	require(err)
	fixtureHash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(fixtureEntropy[:])), bcrypt.MinCost)
	require(err)
	fixtureDigest := fmt.Sprintf("%x", sha256.Sum256(fixtureHash))
	fixtureNames := map[uint64]string{1: "fixture-admin", 2: "fixture-operator", 3: "fixture-viewer"}
	fixtureEmails := map[uint64]string{1: "admin@example.invalid", 2: "operator@example.invalid", 3: "viewer@example.invalid"}
	fixtureIdentities := make(map[uint64]string, len(fixtureNames))
	for role, name := range fixtureNames {
		fixtureIdentities[role] = fmt.Sprintf("%x", sha256.Sum256([]byte(name+"|"+fixtureEmails[role])))
	}
	audit := func() Report { r, err := auditWithLegacyDigest(ctx, db, fixtureDigest); require(err); return r }
	provision := func(admin *Admin, retire bool) error {
		return provisionWithLegacyPolicy(ctx, db, admin, retire, fixtureDigest, fixtureIdentities)
	}
	exec := func(q string) { t.Helper(); _, err := db.ExecContext(ctx, q); require(err) }
	execArgs := func(q string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, q, args...); require(err) }
	if get("SELECT COUNT(*) FROM users") != "0" {
		t.Fatal("requires an empty disposable schema")
	}
	// Exercise the reserved-slot branch as well as the empty-schema unit test.
	execArgs(`INSERT INTO users (id,username,email,password_hash,full_name,role_id,status)
 VALUES (1,?,?,?, ?,1,'inactive')`, "__vms_unprovisioned__", "unprovisioned@example.invalid", "!", "fixture")
	if r := audit(); !r.Unprovisioned || get("SELECT COUNT(*) FROM users") != "1" || !errors.Is(r.Check(), ErrUnsafe) {
		t.Fatal("disposable schema required")
	}
	missing := `SELECT COUNT(*) FROM permissions p LEFT JOIN role_permissions rp
 ON rp.permission_id=p.id AND rp.role_id=1 WHERE p.status='active' AND rp.id IS NULL`
	if get(missing) != "0" {
		t.Fatal("initial global administrator lacks active permissions")
	}
	var seed [16]byte
	_, err = rand.Read(seed[:])
	require(err)
	admin := &Admin{Username: "firstadmin", Email: "first@example.invalid", Password: []byte(hex.EncodeToString(seed[:]))}
	if os.Getenv("VMS_PROVISIONING_TEST_UPGRADE") == "1" {
		exec("DELETE FROM role_permissions WHERE role_id=1 AND permission_id=(SELECT id FROM permissions WHERE permission='recording_schedules.read')")
		execArgs("UPDATE users SET username=?,email=?,password_hash=?,full_name=?,status='active' WHERE id=1",
			fixtureNames[1], fixtureEmails[1], string(fixtureHash), "fixture admin")
		execArgs(`INSERT INTO users (id,username,email,password_hash,full_name,role_id,status)
 VALUES (2,?,?,?,?,2,'active'), (3,?,?,?,?,3,'active')`,
			fixtureNames[2], fixtureEmails[2], string(fixtureHash), "fixture operator",
			fixtureNames[3], fixtureEmails[3], string(fixtureHash), "fixture viewer")
		if r := audit(); r.Demo != 3 || r.Check() == nil {
			t.Fatal("legacy installation not detected")
		}
		exec("INSERT INTO user_sessions(user_id,refresh_token_hash,expires_at) SELECT id,SHA2(username,256),DATE_ADD(NOW(),INTERVAL 1 HOUR) FROM users")
		if !errors.Is(provision(nil, true), ErrUnsafe) || audit().Demo != 3 {
			t.Fatal("last administrator must be preserved")
		}
		if !errors.Is(provision(admin, false), ErrConflict) {
			t.Fatal("implicit takeover")
		}
		exec("UPDATE users SET username='customized' WHERE role_id=2")
		if !errors.Is(provision(admin, true), ErrUnsafe) || audit().Demo != 3 {
			t.Fatal("customized account was not preserved")
		}
		execArgs("UPDATE users SET username=? WHERE role_id=2", fixtureNames[2])
		require(provision(admin, true))
		if get("SELECT COUNT(*) FROM user_sessions WHERE is_active") != "0" {
			t.Fatal("sessions not revoked")
		}
	} else {
		require(provision(admin, false))
	}
	require(audit().Check())
	if os.Getenv("VMS_PROVISIONING_TEST_UPGRADE") == "1" && get(missing) != "1" {
		t.Fatal("provisioning restored an intentional permission revocation")
	}
	digest := get("SELECT password_hash FROM users WHERE id=1 AND force_password_change=1 AND status='active'")
	require(bcrypt.CompareHashAndPassword([]byte(digest), admin.Password))
	if !errors.Is(provision(admin, true), ErrConflict) {
		t.Fatal("repeated initialization must fail")
	}
	require(provision(nil, true))
	if get("SELECT password_hash FROM users WHERE id=1") != digest {
		t.Fatal("administrator changed on rerun")
	}
}
