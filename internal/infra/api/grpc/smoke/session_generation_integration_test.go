//go:build integration

package smoke_test

import (
	"context"
	"sync"
	"testing"
	"time"

	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestSmoke_VmsDatabaseSessionGeneration(t *testing.T) {
	conn := newPersistenceSmokeConn(t)
	iam := iampb.NewVmsDatabaseIamServiceClient(conn)
	auth := authpb.NewVmsDatabaseAuthServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	username := "session_gen_" + randomHex(t, 6)
	active := iampb.EntityStatus_ENTITY_STATUS_ACTIVE
	role, err := iam.CreateRole(ctx, &iampb.CreateRoleRequest{Name: username, Status: active})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = iam.DeleteRole(cleanupCtx, &iampb.DeleteRoleRequest{RoleId: role.GetRole().GetId()})
	})
	password := "SyntheticPassword1!"
	user, err := iam.CreateUser(ctx, &iampb.CreateUserRequest{
		Username: username, Email: username + "@example.test", Password: password,
		FullName: "Smoke Session", RoleId: role.GetRole().GetId(), Status: active,
	})
	if err != nil {
		t.Fatal(err)
	}
	userID := user.GetUser().GetId()
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = iam.DeleteUser(cleanupCtx, &iampb.DeleteUserRequest{UserId: userID})
	})

	authenticate := func() uint64 {
		t.Helper()
		out, err := auth.AuthenticateUser(ctx, &authpb.AuthenticateUserRequest{UsernameOrEmail: username, Password: password})
		if err != nil || out.GetAuthGeneration() == 0 {
			t.Fatalf("authenticate: generation=%d err=%v", out.GetAuthGeneration(), err)
		}
		return out.GetAuthGeneration()
	}
	newSession := func(generation uint64) *authpb.CreateSessionForGenerationRequest {
		return &authpb.CreateSessionForGenerationRequest{
			AuthGeneration: generation,
			Session: &authpb.CreateSessionRequest{
				UserId: userID, RefreshTokenHash: randomHex(t, 32), ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)),
			},
		}
	}
	expectActive := func(id uint64, active bool) {
		t.Helper()
		out, err := auth.GetSessionById(ctx, &authpb.GetSessionByIdRequest{SessionId: id})
		if !active && status.Code(err) == codes.NotFound {
			return
		}
		if err != nil || out.GetIsActive() != active {
			t.Fatalf("session %d: active=%v, want %v; err=%v", id, out.GetIsActive(), active, err)
		}
	}

	generation := authenticate()
	var wg sync.WaitGroup
	var responses [2]*authpb.CreateSessionForGenerationResponse
	var errs [2]error
	for i := range responses {
		req := newSession(generation)
		wg.Go(func() { responses[i], errs[i] = auth.CreateSessionForGeneration(ctx, req) })
	}
	wg.Wait()
	for i, response := range responses {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		expectActive(response.GetSessionId(), true)
	}

	var issued *authpb.CreateSessionForGenerationResponse
	var issueErr, logoutErr error
	req := newSession(generation)
	start := make(chan struct{})
	wg.Go(func() {
		<-start
		issued, issueErr = auth.CreateSessionForGeneration(ctx, req)
	})
	wg.Go(func() {
		<-start
		_, logoutErr = auth.LogoutUserSessions(ctx, &authpb.LogoutUserSessionsRequest{UserId: userID})
	})
	close(start)
	wg.Wait()
	if logoutErr != nil {
		t.Fatal(logoutErr)
	}
	if issueErr == nil {
		expectActive(issued.GetSessionId(), false)
	} else if status.Code(issueErr) != codes.Unauthenticated {
		t.Fatalf("concurrent issuance: %v", issueErr)
	}
	for _, response := range responses {
		expectActive(response.GetSessionId(), false)
	}
	if _, err := auth.CreateSessionForGeneration(ctx, newSession(generation)); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("generation from before logout accepted: %v", err)
	}

	beforePasswordChange := authenticate()
	password = "SyntheticPassword2!"
	if _, err := iam.UpdateUser(ctx, &iampb.UpdateUserRequest{UserId: userID, Password: &password}); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateSessionForGeneration(ctx, newSession(beforePasswordChange)); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("generation from before password change accepted: %v", err)
	}
	if _, err := auth.CreateSessionForGeneration(ctx, newSession(authenticate())); err != nil {
		t.Fatalf("current password proof rejected: %v", err)
	}

	inactive := iampb.EntityStatus_ENTITY_STATUS_INACTIVE
	if _, err := iam.UpdateUser(ctx, &iampb.UpdateUserRequest{UserId: userID, Status: &inactive}); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateSession(ctx, newSession(0).GetSession()); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("legacy session created for inactive user: %v", err)
	}
}
