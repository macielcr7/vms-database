//go:build integration

package smoke_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

func TestSmoke_VmsDatabaseRolePermissionKeyPages(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	iam := iampb.NewVmsDatabaseIamServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	prefix := "rbac_key_fixture_" + randomHex(t, 6) + "."
	roleID := insertRPCFixture(t, db, "INSERT INTO roles (name) VALUES (?)", prefix)
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM roles WHERE id = ?", roleID); err != nil {
			t.Error(err)
		}
		if _, err := db.ExecContext(context.Background(), "DELETE FROM permissions WHERE LEFT(permission, ?) = ?", len(prefix), prefix); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.ExecContext(ctx, `
INSERT INTO permissions (permission, status)
WITH RECURSIVE numbers AS (SELECT 0 AS n UNION ALL SELECT n + 1 FROM numbers WHERE n < 999)
SELECT CONCAT(?, LPAD(n, 4, '0')), 'active' FROM numbers
UNION ALL SELECT CONCAT(?, '1000'), 'active'
UNION ALL SELECT CONCAT(?, '1001'), 'inactive'
`, prefix, prefix, prefix); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
INSERT INTO role_permissions (role_id, permission_id)
SELECT ?, id FROM permissions WHERE LEFT(permission, ?) = ?
`, roleID, len(prefix), prefix); err != nil {
		t.Fatal(err)
	}

	first, err := iam.ListActiveRolePermissionKeys(ctx, &iampb.ListActiveRolePermissionKeysRequest{RoleId: roleID})
	if err != nil || len(first.GetPermissionKeys()) != 1000 || first.GetNextAfterPermissionId() == 0 {
		t.Fatalf("first page: keys=%d, next=%d, err=%v", len(first.GetPermissionKeys()), first.GetNextAfterPermissionId(), err)
	}
	last, err := iam.ListActiveRolePermissionKeys(ctx, &iampb.ListActiveRolePermissionKeysRequest{
		RoleId: roleID, AfterPermissionId: first.GetNextAfterPermissionId(),
	})
	if err != nil || len(last.GetPermissionKeys()) != 1 || last.GetNextAfterPermissionId() != 0 {
		t.Fatalf("last page: keys=%d, next=%d, err=%v", len(last.GetPermissionKeys()), last.GetNextAfterPermissionId(), err)
	}
	keys := append(slices.Clone(first.GetPermissionKeys()), last.GetPermissionKeys()...)
	slices.Sort(keys)
	for n, key := range keys {
		if want := fmt.Sprintf("%s%04d", prefix, n); key != want {
			t.Fatalf("key %d: got %q, want %q", n, key, want)
		}
	}
}
