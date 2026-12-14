//go:build integration

package smoke_test

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	idempb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestSmoke_VmsDatabaseServiceAccountIssuanceReceipt(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires direct access to the disposable MySQL fixture")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	conn := newPersistenceSmokeConn(t)
	keys := idempb.NewVmsDatabaseIdempotencyServiceClient(conn)
	iam := iampb.NewVmsDatabaseIamServiceClient(conn)
	auth := authpb.NewVmsDatabaseAuthServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	suffix := randomHex(t, 10)
	scope, clientID := "smoke.issuance."+suffix, "vms_sa_"+suffix
	owner, replay := &commonpb.RequestContext{RequestId: "original"}, &commonpb.RequestContext{RequestId: "replay"}
	hash := randomHex(t, 32)
	active := iampb.EntityStatus_ENTITY_STATUS_ACTIVE
	role, err := iam.CreateRole(ctx, &iampb.CreateRoleRequest{Name: "issuance_" + suffix, Status: active})
	if err != nil {
		t.Fatal(err)
	}
	roleID := role.GetRole().GetId()
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanup, "DELETE FROM service_accounts WHERE client_id = ?", clientID); err != nil {
			t.Error(err)
		}
		if _, err := iam.DeleteRole(cleanup, &iampb.DeleteRoleRequest{RoleId: roleID}); err != nil {
			t.Error(err)
		}
		if _, err := db.ExecContext(cleanup, "DELETE FROM idempotency_keys WHERE scope = ?", scope); err != nil {
			t.Error(err)
		}
	})
	acquire := func(key string, rctx *commonpb.RequestContext, want idempb.AcquireStatus) *structpb.Struct {
		t.Helper()
		resp, err := keys.AcquireIdempotencyKey(ctx, &idempb.AcquireIdempotencyKeyRequest{
			Context: rctx, Scope: scope, IdempotencyKey: key, RequestHash: hash, TtlSeconds: 60,
		})
		if err != nil || resp.GetStatus() != want {
			t.Fatalf("acquire %q: status=%v, want %v; error=%v", key, resp.GetStatus(), want, err)
		}
		return resp.GetCachedResponse()
	}
	begin := func(key string, rctx *commonpb.RequestContext) {
		t.Helper()
		_, err := keys.BeginIdempotencyExecution(ctx, &idempb.BeginIdempotencyExecutionRequest{
			Context: rctx, Scope: scope, IdempotencyKey: key,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	issue := func(req *iampb.IssueServiceAccountSecretRequest, want codes.Code) {
		t.Helper()
		// Discard the result and exercise the replay without a Gateway completion.
		_, err := iam.IssueServiceAccountSecret(ctx, req)
		if status.Code(err) != want {
			t.Fatalf("issuance %q: status=%v, want %v", req.GetIdempotencyKey(), status.Code(err), want)
		}
	}
	assertReceipt := func(key string, want int) {
		t.Helper()
		fields := acquire(key, replay, idempb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED).GetFields()
		if len(fields) != 3 || !fields[idempotency.ServiceAccountSecretIssued].GetBoolValue() || !fields["__http_body_empty"].GetBoolValue() || fields["__http_status"].GetNumberValue() != float64(want) {
			t.Fatalf("expected a status-only issuance receipt for %q", key)
		}
	}
	checkSecret := func(secret string, want codes.Code) uint64 {
		t.Helper()
		resp, err := auth.AuthenticateServiceAccount(ctx, &authpb.AuthenticateServiceAccountRequest{ClientId: clientID, ClientSecret: secret})
		if status.Code(err) != want {
			t.Fatalf("authenticate: status=%v, want %v", status.Code(err), want)
		}
		return resp.GetServiceAccountId()
	}
	const acquired = idempb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED
	create := &iampb.CreateServiceAccountRequest{ClientId: clientID, ClientSecret: "synthetic-original-secret", Name: "Receipt fixture", RoleId: roleID, Status: active}
	createRequest := &iampb.IssueServiceAccountSecretRequest{
		Scope: scope, IdempotencyKey: "create", OwnerToken: owner.GetRequestId(),
		Mutation: &iampb.IssueServiceAccountSecretRequest_Create{Create: create},
	}
	acquire("create", owner, acquired)
	issue(createRequest, codes.FailedPrecondition)
	begin("create", owner)

	// A foreign key failure after setting the receipt must roll back the receipt.
	create.RoleId = 1000000000
	issue(createRequest, codes.Internal)
	if cached := acquire("create", replay, idempb.AcquireStatus_ACQUIRE_STATUS_ALREADY_IN_PROGRESS); cached != nil {
		t.Fatal("failed INSERT left a committed receipt")
	}
	create.RoleId = roleID
	issue(createRequest, codes.OK)
	assertReceipt("create", http.StatusCreated)
	issue(createRequest, codes.FailedPrecondition)
	accountID := checkSecret(create.GetClientSecret(), codes.OK)
	if accountID == 0 {
		t.Fatal("committed service account is missing")
	}

	acquire("rotate", owner, acquired)
	begin("rotate", owner)
	rotate := &iampb.RotateServiceAccountSecretRequest{ServiceAccountId: accountID, ClientSecret: "synthetic-rotated-secret"}
	rotateRequest := &iampb.IssueServiceAccountSecretRequest{
		Scope: scope, IdempotencyKey: "rotate", OwnerToken: replay.GetRequestId(),
		Mutation: &iampb.IssueServiceAccountSecretRequest_Rotate{Rotate: rotate},
	}
	issue(rotateRequest, codes.FailedPrecondition)
	checkSecret(create.GetClientSecret(), codes.OK)
	rotateRequest.OwnerToken = owner.GetRequestId()
	issue(rotateRequest, codes.OK)
	assertReceipt("rotate", http.StatusOK)
	checkSecret(rotate.GetClientSecret(), codes.OK)
	checkSecret(create.GetClientSecret(), codes.Unauthenticated)

	envelope, err := structpb.NewStruct(map[string]any{"__http_status": http.StatusServiceUnavailable})
	if err != nil {
		t.Fatal(err)
	}
	_, err = keys.CompleteIdempotencyKey(ctx, &idempb.CompleteIdempotencyKeyRequest{
		Context: owner, Scope: scope, IdempotencyKey: "rotate", ResponseJson: envelope, OutcomeUnknown: true,
	})
	if status.Code(err) != codes.NotFound {
		t.Fatal("a delayed Gateway completion must not replace the issuance receipt")
	}
	assertReceipt("rotate", http.StatusOK)
	if _, err := db.ExecContext(ctx, "UPDATE idempotency_keys SET expires_at = CURRENT_TIMESTAMP - INTERVAL 1 SECOND WHERE scope = ? AND idempotency_key = 'rotate'", scope); err != nil {
		t.Fatal(err)
	}
	acquire("rotate", replay, acquired)
	begin("rotate", replay)
	issue(rotateRequest, codes.FailedPrecondition)
	checkSecret(rotate.GetClientSecret(), codes.OK)
}
