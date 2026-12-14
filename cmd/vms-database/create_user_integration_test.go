//go:build integration

package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestSmoke_ProvisionUser(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	addr := os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR")
	if dsn == "" || addr == "" {
		t.Skip("requires a fresh MySQL smoke database and gRPC service")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal("cannot open the smoke database")
	}
	defer db.Close()

	var initialUsers int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users").Scan(&initialUsers); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if initialUsers != 0 {
		t.Fatalf("expected an empty account table on a fresh install, got %d rows", initialUsers)
	}

	for _, grant := range []struct{ role, permission string }{
		{"admin", "users.write"},
		{"admin", "recording_schedules.read"},
		{"admin", "recording_schedules.write"},
		{"admin", "evidence.read"},
		{"admin", "service_accounts.read"},
		{"admin", "service_accounts.write"},
		{"admin", "service_accounts.delete"},
		{"operator", "recordings.write"},
		{"viewer", "cameras.read"},
	} {
		var count int
		err := db.QueryRowContext(ctx, `
SELECT COUNT(*) FROM role_permissions rp
JOIN roles r ON r.id = rp.role_id
JOIN permissions p ON p.id = rp.permission_id
WHERE r.name = ? AND p.permission = ? AND rp.granted_by IS NULL
`, grant.role, grant.permission).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("system grant %s/%s missing: count=%d err=%v", grant.role, grant.permission, count, err)
		}
	}

	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal("cannot generate fixture password")
	}
	password := hex.EncodeToString(random[:])
	email := strings.Repeat("s", 48) + "@example.test"
	args := []string{"--email", email, "--username", "bootstrap-smoke", "--name", "Bootstrap Smoke", "--role", "admin"}
	if err := createUser(ctx, args, strings.NewReader(password+"\n"), io.Discard, io.Discard, dsn); err != nil {
		t.Fatalf("create administrator: %v", err)
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("prepare smoke gRPC client: %v", err)
	}
	defer conn.Close()
	auth := authpb.NewVmsDatabaseAuthServiceClient(conn)
	request := &authpb.AuthenticateUserRequest{UsernameOrEmail: email, Password: password}
	before, err := auth.AuthenticateUser(ctx, request, grpc.WaitForReady(true))
	if err != nil || before.GetUserId() == 0 || before.GetRoleId() != 1 || !before.GetForcePasswordChange() {
		t.Fatalf("administrator authentication or role check failed: %v", err)
	}

	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal("cannot generate replacement fixture password")
	}
	otherPassword := hex.EncodeToString(random[:])
	if err := createUser(ctx, args, strings.NewReader(otherPassword+"\n"), io.Discard, io.Discard, dsn); err != nil {
		t.Fatalf("repeat provisioning: %v", err)
	}
	args[len(args)-1] = "viewer"
	if err := createUser(ctx, args, strings.NewReader(otherPassword+"\n"), io.Discard, io.Discard, dsn); !errors.Is(err, portscommon.ErrConflict) {
		t.Fatalf("expected an identity conflict when changing a role, got %v", err)
	}

	after, err := auth.AuthenticateUser(ctx, request)
	if err != nil || before.GetUserId() != after.GetUserId() || before.GetRoleId() != after.GetRoleId() {
		t.Fatalf("existing credentials or role did not survive provisioning: %v", err)
	}

	if _, err := db.ExecContext(ctx, "UPDATE users SET status = ? WHERE id = ?", "inactive", before.GetUserId()); err != nil {
		t.Fatalf("disable fixture account: %v", err)
	}
	args[len(args)-1] = "admin"
	if err := createUser(ctx, args, strings.NewReader(otherPassword+"\n"), io.Discard, io.Discard, dsn); !errors.Is(err, portscommon.ErrConflict) {
		t.Fatalf("expected a conflict for the inactive account, got %v", err)
	}
	var accountStatus string
	if err := db.QueryRowContext(ctx, "SELECT status FROM users WHERE id = ?", before.GetUserId()).Scan(&accountStatus); err != nil || accountStatus != "inactive" {
		t.Fatalf("inactive account was modified: status=%q err=%v", accountStatus, err)
	}
}
