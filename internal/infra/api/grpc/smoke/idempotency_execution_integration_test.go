//go:build integration

package smoke_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	idempb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func newPersistenceSmokeConn(t *testing.T) *grpc.ClientConn {
	t.Helper()
	addr := strings.TrimSpace(os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:50051"
	}
	conn, err := dial(addr, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestSmoke_VmsDatabaseIdempotencyExecution(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires direct access to the disposable MySQL fixture")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn := newPersistenceSmokeConn(t)
	keys := idempb.NewVmsDatabaseIdempotencyServiceClient(conn)
	iam := iampb.NewVmsDatabaseIamServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	scope := "smoke.execution." + randomHex(t, 8)
	query := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		_, _ = db.ExecContext(ctx, "DELETE FROM idempotency_keys WHERE scope = ?", scope)
	}()
	expire := func(key string) {
		t.Helper()
		query("UPDATE idempotency_keys SET expires_at = CURRENT_TIMESTAMP - INTERVAL 1 SECOND WHERE scope = ? AND idempotency_key = ?", scope, key)
	}
	old := &commonpb.RequestContext{RequestId: "old"}
	next := &commonpb.RequestContext{RequestId: "next"}
	hash := randomHex(t, 32)
	acquire := func(key string, owner *commonpb.RequestContext, want idempb.AcquireStatus) *idempb.AcquireIdempotencyKeyResponse {
		t.Helper()
		out, err := keys.AcquireIdempotencyKey(ctx, &idempb.AcquireIdempotencyKeyRequest{
			Context: owner, Scope: scope, IdempotencyKey: key, RequestHash: hash, TtlSeconds: 60,
		})
		if err != nil || out.GetStatus() != want {
			t.Fatalf("acquire %s: status=%v, want %v; err=%v", key, out.GetStatus(), want, err)
		}
		return out
	}
	begin := func(key string, owner *commonpb.RequestContext, want codes.Code) {
		t.Helper()
		_, err := keys.BeginIdempotencyExecution(ctx, &idempb.BeginIdempotencyExecutionRequest{
			Context: owner, Scope: scope, IdempotencyKey: key,
		})
		if status.Code(err) != want {
			t.Fatalf("begin %s: %v, want %v", key, err, want)
		}
	}

	const acquired = idempb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED
	acquire("unstarted", old, acquired)
	expire("unstarted")
	acquire("unstarted", next, acquired)
	begin("unstarted", old, codes.FailedPrecondition)
	begin("unstarted", next, codes.OK)
	begin("unstarted", next, codes.FailedPrecondition)

	key := "response-lost"
	acquire(key, old, acquired)
	begin(key, old, codes.OK)
	role, err := iam.CreateRole(ctx, &iampb.CreateRoleRequest{
		Name: "idempotent_" + randomHex(t, 6), Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = iam.DeleteRole(ctx, &iampb.DeleteRoleRequest{RoleId: role.GetRole().GetId()}) }()
	expire(key)
	acquire(key, next, idempb.AcquireStatus_ACQUIRE_STATUS_OUTCOME_UNKNOWN)
	_, err = keys.ReleaseIdempotencyKey(ctx, &idempb.ReleaseIdempotencyKeyRequest{
		Context: old, Scope: scope, IdempotencyKey: key, ErrorMessage: "simulated failure after commit",
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("released execution after domain commit: %v", err)
	}

	envelope, err := structpb.NewStruct(map[string]any{"role_id": "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = keys.CompleteIdempotencyKey(ctx, &idempb.CompleteIdempotencyKeyRequest{
		Context: old, Scope: scope, IdempotencyKey: key, ResponseJson: envelope,
	})
	if err != nil {
		t.Fatalf("original execution could not commit its envelope: %v", err)
	}
	acquire(key, next, acquired) // A confirmed result follows the usual expiry rule.

	key = "unknown-result"
	acquire(key, old, acquired)
	begin(key, old, codes.OK)
	_, err = keys.CompleteIdempotencyKey(ctx, &idempb.CompleteIdempotencyKeyRequest{
		Context: old, Scope: scope, IdempotencyKey: key, ResponseJson: envelope, OutcomeUnknown: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	replayed := acquire(key, next, idempb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED)
	if got := replayed.GetCachedResponse().GetFields()["role_id"].GetStringValue(); got != "fixture" {
		t.Fatalf("cached response=%q", got)
	}
	expire(key)
	acquire(key, next, idempb.AcquireStatus_ACQUIRE_STATUS_OUTCOME_UNKNOWN)
}
