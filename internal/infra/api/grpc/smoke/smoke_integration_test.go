//go:build integration
// +build integration

package smoke_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	idempotencypb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestSmoke_VmsDatabase(t *testing.T) {
	addr := strings.TrimSpace(os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR"))
	if addr == "" {
		addr = "127.0.0.1:50051"
	}

	conn, err := dial(addr, 30*time.Second)
	if err != nil {
		t.Fatalf("dial grpc addr=%q: %v", addr, err)
	}
	defer conn.Close()

	if err := waitForServing(conn, 30*time.Second); err != nil {
		t.Fatalf("grpc health not serving: %v", err)
	}

	core := corepb.NewVmsDatabaseCoreServiceClient(conn)
	catalog := catalogpb.NewVmsDatabaseCatalogServiceClient(conn)
	iam := iampb.NewVmsDatabaseIamServiceClient(conn)
	auth := authpb.NewVmsDatabaseAuthServiceClient(conn)
	idem := idempotencypb.NewVmsDatabaseIdempotencyServiceClient(conn)
	media := mediapb.NewVmsDatabaseMediaServiceClient(conn)
	system := systempb.NewVmsDatabaseSystemServiceClient(conn)

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())

	// -----------------------------------------------------------------------------
	// Catalog/Core — DVR/Camera (CRUD + include_credentials=false)
	// -----------------------------------------------------------------------------

	dvrIP := nextIPv4()
	dvrPassword := "smoke_pwd_" + suffix

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		resp, err := catalog.CreateDvr(ctx, &catalogpb.CreateDvrRequest{
			Name:         "smoke_dvr_" + suffix,
			IpAddress:    dvrIP,
			Port:         37777,
			Username:     "admin",
			Password:     dvrPassword,
			Manufacturer: "dahua",
			Model:        "m1",
			Status:       commonpb.DvrStatus_DVR_STATUS_ACTIVE,
			MaxChannels:  32,
		})
		if err != nil {
			t.Fatalf("CreateDvr: %v", err)
		}
		if resp.GetDvr().GetId() == 0 {
			t.Fatalf("CreateDvr: id=0")
		}
	}

	var dvrID uint64
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		listResp, err := catalog.ListDvrs(ctx, &catalogpb.ListDvrsRequest{
			IncludeCredentials: false,
		})
		if err != nil {
			t.Fatalf("ListDvrs: %v", err)
		}
		for _, d := range listResp.GetItems() {
			if d.GetIpAddress() == dvrIP {
				dvrID = d.GetId()
				if d.GetPassword() != "" {
					t.Fatalf("ListDvrs(include_credentials=false): password=%q want empty", d.GetPassword())
				}
				break
			}
		}
		if dvrID == 0 {
			t.Fatalf("ListDvrs: created dvr not found (ip=%q)", dvrIP)
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		getResp, err := core.GetDvr(ctx, &corepb.GetDvrRequest{
			DvrId:              dvrID,
			IncludeCredentials: false,
		})
		if err != nil {
			t.Fatalf("GetDvr: %v", err)
		}
		if getResp.GetDvr().GetPassword() != "" {
			t.Fatalf("GetDvr(include_credentials=false): password=%q want empty", getResp.GetDvr().GetPassword())
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		activeResp, err := core.ListActiveDvrs(ctx, &corepb.ListActiveDvrsRequest{
			IncludeCredentials: false,
		})
		if err != nil {
			t.Fatalf("ListActiveDvrs: %v", err)
		}
		found := false
		for _, d := range activeResp.GetDvrs() {
			if d.GetId() == dvrID {
				found = true
				if d.GetPassword() != "" {
					t.Fatalf("ListActiveDvrs(include_credentials=false): password=%q want empty", d.GetPassword())
				}
				break
			}
		}
		if !found {
			t.Fatalf("ListActiveDvrs: created dvr not found (id=%d)", dvrID)
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		newName := "smoke_dvr_updated_" + suffix
		_, err := catalog.UpdateDvr(ctx, &catalogpb.UpdateDvrRequest{
			DvrId: dvrID,
			Name:  &newName,
		})
		if err != nil {
			t.Fatalf("UpdateDvr: %v", err)
		}
	}

	// Ensure duplicate endpoint (IP+port) returns AlreadyExists.
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		_, err := catalog.CreateDvr(ctx, &catalogpb.CreateDvrRequest{
			Name:         "smoke_dvr_dup_" + suffix,
			IpAddress:    dvrIP,
			Port:         37777,
			Username:     "admin",
			Password:     "dup",
			Manufacturer: "dahua",
			Status:       commonpb.DvrStatus_DVR_STATUS_ACTIVE,
		})
		if status.Code(err) != codes.AlreadyExists {
			t.Fatalf("CreateDvr(duplicate endpoint): code=%v err=%v want %v", status.Code(err), err, codes.AlreadyExists)
		}
	}

	var cameraID uint64
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		resp, err := catalog.CreateCamera(ctx, &catalogpb.CreateCameraRequest{
			DvrId:            dvrID,
			Channel:          1,
			Name:             "smoke_cam_" + suffix,
			StreamType:       commonpb.StreamType_STREAM_TYPE_MAIN,
			Status:           commonpb.CameraStatus_CAMERA_STATUS_ACTIVE,
			RecordingEnabled: true,
			StreamingEnabled: true,
		})
		if err != nil {
			t.Fatalf("CreateCamera: %v", err)
		}
		cameraID = resp.GetCamera().GetId()
		if cameraID == 0 {
			t.Fatalf("CreateCamera: id=0")
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		getResp, err := core.GetCamera(ctx, &corepb.GetCameraRequest{CameraId: cameraID})
		if err != nil {
			t.Fatalf("GetCamera: %v", err)
		}
		if getResp.GetCamera().GetDvrId() != dvrID {
			t.Fatalf("GetCamera: dvr_id=%d want %d", getResp.GetCamera().GetDvrId(), dvrID)
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		listResp, err := core.ListCamerasByDvr(ctx, &corepb.ListCamerasByDvrRequest{DvrId: dvrID})
		if err != nil {
			t.Fatalf("ListCamerasByDvr: %v", err)
		}
		found := false
		for _, c := range listResp.GetCameras() {
			if c.GetId() == cameraID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("ListCamerasByDvr: created camera not found (id=%d)", cameraID)
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		newName := "smoke_cam_updated_" + suffix
		_, err := catalog.UpdateCamera(ctx, &catalogpb.UpdateCameraRequest{
			CameraId: cameraID,
			Name:     &newName,
		})
		if err != nil {
			t.Fatalf("UpdateCamera: %v", err)
		}
	}

	// -----------------------------------------------------------------------------
	// IAM/Auth — CRUD + auth/session flow (sem depender do seed do admin)
	// -----------------------------------------------------------------------------

	var permissionID uint64
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		permStr := "smoke.permission." + suffix
		resp, err := iam.CreatePermission(ctx, &iampb.CreatePermissionRequest{
			Permission:  permStr,
			Description: "smoke",
			Status:      iampb.EntityStatus_ENTITY_STATUS_ACTIVE,
		})
		if err != nil {
			t.Fatalf("CreatePermission: %v", err)
		}
		permissionID = resp.GetPermission().GetId()
		if permissionID == 0 {
			t.Fatalf("CreatePermission: id=0")
		}
	}

	var roleID uint64
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		resp, err := iam.CreateRole(ctx, &iampb.CreateRoleRequest{
			Name:        "smoke_role_" + suffix,
			Description: "smoke",
			Status:      iampb.EntityStatus_ENTITY_STATUS_ACTIVE,
		})
		if err != nil {
			t.Fatalf("CreateRole: %v", err)
		}
		roleID = resp.GetRole().GetId()
		if roleID == 0 {
			t.Fatalf("CreateRole: id=0")
		}
	}

	var rolePermID uint64
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		resp, err := iam.CreateRolePermission(ctx, &iampb.CreateRolePermissionRequest{
			RoleId:       roleID,
			PermissionId: permissionID,
			GrantedBy:    0, // NULL no DB; evita depender do seed admin.
		})
		if err != nil {
			t.Fatalf("CreateRolePermission: %v", err)
		}
		rolePermID = resp.GetRolePermission().GetId()
		if rolePermID == 0 {
			t.Fatalf("CreateRolePermission: id=0")
		}
	}

	userPassword := "smoke_user_pwd_" + suffix
	var userID uint64
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		resp, err := iam.CreateUser(ctx, &iampb.CreateUserRequest{
			Username: "smoke_user_" + suffix,
			Email:    "smoke_" + suffix + "@example.com",
			Password: userPassword,
			FullName: "Smoke User",
			RoleId:   roleID,
			Status:   iampb.EntityStatus_ENTITY_STATUS_ACTIVE,
		})
		if err != nil {
			t.Fatalf("CreateUser: %v", err)
		}
		userID = resp.GetUser().GetId()
		if userID == 0 {
			t.Fatalf("CreateUser: id=0")
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		_, err := iam.GetUser(ctx, &iampb.GetUserRequest{UserId: userID})
		if err != nil {
			t.Fatalf("GetUser: %v", err)
		}
	}

	// Authenticate + session flow.
	var sessionID uint64
	refreshHash1 := randomHex(t, 32)
	refreshHash2 := randomHex(t, 32)
	expiresAt := time.Now().UTC().Add(24 * time.Hour)
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := auth.AuthenticateUser(ctx, &authpb.AuthenticateUserRequest{
			UsernameOrEmail: "smoke_user_" + suffix,
			Password:        userPassword,
		})
		if err != nil {
			t.Fatalf("AuthenticateUser: %v", err)
		}
		if out.GetUserId() != userID {
			t.Fatalf("AuthenticateUser: user_id=%d want %d", out.GetUserId(), userID)
		}
		if out.GetRoleId() != roleID {
			t.Fatalf("AuthenticateUser: role_id=%d want %d", out.GetRoleId(), roleID)
		}
	}
	{
		lockoutIP := "198.51.100.10"
		baseNow := time.Now().UTC()
		policy := &authpb.LoginLockoutPolicy{
			Threshold:          3,
			WindowSeconds:      300,
			BaseLockoutSeconds: 60,
			MaxLockoutSeconds:  600,
		}

		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		initialState, err := auth.GetLoginLockoutState(ctx, &authpb.GetLoginLockoutStateRequest{
			UsernameOrEmail: "smoke_user_" + suffix,
			IpAddress:       lockoutIP,
			Now:             timestamppb.New(baseNow),
		})
		if err != nil {
			t.Fatalf("GetLoginLockoutState(initial): %v", err)
		}
		if initialState.GetState().GetActive() {
			t.Fatalf("GetLoginLockoutState(initial): expected inactive")
		}

		for attempt := 1; attempt <= 3; attempt++ {
			out, err := auth.RegisterLoginFailure(ctx, &authpb.RegisterLoginFailureRequest{
				UsernameOrEmail: "smoke_user_" + suffix,
				IpAddress:       lockoutIP,
				Now:             timestamppb.New(baseNow.Add(time.Duration(attempt) * time.Second)),
				Policy:          policy,
			})
			if err != nil {
				t.Fatalf("RegisterLoginFailure(attempt=%d): %v", attempt, err)
			}
			if attempt < 3 && out.GetState().GetActive() {
				t.Fatalf("RegisterLoginFailure(attempt=%d): expected inactive", attempt)
			}
			if attempt == 3 {
				if !out.GetLockoutTriggered() {
					t.Fatalf("RegisterLoginFailure(attempt=3): expected lockout_triggered")
				}
				if !out.GetState().GetActive() {
					t.Fatalf("RegisterLoginFailure(attempt=3): expected active")
				}
				if out.GetState().GetRetryAfterSeconds() == 0 {
					t.Fatalf("RegisterLoginFailure(attempt=3): expected retry_after_seconds > 0")
				}
			}
		}

		clearResp, err := auth.ClearLoginLockoutState(ctx, &authpb.ClearLoginLockoutStateRequest{
			UsernameOrEmail: "smoke_user_" + suffix,
			IpAddress:       lockoutIP,
		})
		if err != nil {
			t.Fatalf("ClearLoginLockoutState: %v", err)
		}
		if !clearResp.GetCleared() {
			t.Fatalf("ClearLoginLockoutState: expected cleared=true")
		}

		finalState, err := auth.GetLoginLockoutState(ctx, &authpb.GetLoginLockoutStateRequest{
			UsernameOrEmail: "smoke_user_" + suffix,
			IpAddress:       lockoutIP,
			Now:             timestamppb.New(baseNow.Add(5 * time.Second)),
		})
		if err != nil {
			t.Fatalf("GetLoginLockoutState(final): %v", err)
		}
		if finalState.GetState().GetActive() || finalState.GetState().GetFailuresInWindow() != 0 {
			t.Fatalf("GetLoginLockoutState(final): expected cleared state, got %#v", finalState.GetState())
		}
	}
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := auth.CreateSession(ctx, &authpb.CreateSessionRequest{
			UserId:           userID,
			RefreshTokenHash: refreshHash1,
			ExpiresAt:        timestamppb.New(expiresAt),
			IpAddress:        "127.0.0.1",
			UserAgent:        "smoke",
		})
		if err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		sessionID = out.GetSessionId()
		if sessionID == 0 {
			t.Fatalf("CreateSession: session_id=0")
		}
	}
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := auth.GetSessionByRefreshTokenHash(ctx, &authpb.GetSessionByRefreshTokenHashRequest{
			RefreshTokenHash: refreshHash1,
		})
		if err != nil {
			t.Fatalf("GetSessionByRefreshTokenHash: %v", err)
		}
		if out.GetSessionId() != sessionID {
			t.Fatalf("GetSessionByRefreshTokenHash: session_id=%d want %d", out.GetSessionId(), sessionID)
		}
		if out.GetUserId() != userID {
			t.Fatalf("GetSessionByRefreshTokenHash: user_id=%d want %d", out.GetUserId(), userID)
		}
		if out.GetRoleId() != roleID {
			t.Fatalf("GetSessionByRefreshTokenHash: role_id=%d want %d", out.GetRoleId(), roleID)
		}
	}
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		_, err := auth.RotateSessionRefreshToken(ctx, &authpb.RotateSessionRefreshTokenRequest{
			SessionId:        sessionID,
			RefreshTokenHash: refreshHash2,
			ExpiresAt:        timestamppb.New(expiresAt.Add(24 * time.Hour)),
		})
		if err != nil {
			t.Fatalf("RotateSessionRefreshToken: %v", err)
		}
	}
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		_, err := auth.GetSessionByRefreshTokenHash(ctx, &authpb.GetSessionByRefreshTokenHashRequest{
			RefreshTokenHash: refreshHash1,
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("GetSessionByRefreshTokenHash(old hash): code=%v err=%v want %v", status.Code(err), err, codes.NotFound)
		}
	}
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		_, err := auth.GetSessionByRefreshTokenHash(ctx, &authpb.GetSessionByRefreshTokenHashRequest{
			RefreshTokenHash: refreshHash2,
		})
		if err != nil {
			t.Fatalf("GetSessionByRefreshTokenHash(new hash): %v", err)
		}
	}
	currentRefreshHash := refreshHash2
	t.Run("conditional refresh", func(t *testing.T) {
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()
		type rotation struct {
			updated bool
			hash    string
			err     error
		}
		results := make(chan rotation, 2)
		start := make(chan struct{})
		for _, hash := range []string{randomHex(t, 32), randomHex(t, 32)} {
			go func() {
				<-start
				response, err := auth.RotateSessionRefreshTokenIfCurrent(ctx, &authpb.RotateSessionRefreshTokenIfCurrentRequest{
					SessionId:                sessionID,
					ExpectedRefreshTokenHash: refreshHash2,
					RefreshTokenHash:         hash,
					ExpiresAt:                timestamppb.New(expiresAt.Add(48 * time.Hour)),
				})
				results <- rotation{updated: response.GetUpdated(), hash: hash, err: err}
			}()
		}
		close(start)
		winners := 0
		for range 2 {
			result := <-results
			if result.err != nil {
				t.Fatal(result.err)
			}
			if result.updated {
				winners++
				currentRefreshHash = result.hash
			}
		}
		if winners != 1 {
			t.Fatalf("expected one conditional rotation, got %d", winners)
		}
		session, err := auth.GetSessionByRefreshTokenHash(ctx, &authpb.GetSessionByRefreshTokenHashRequest{
			RefreshTokenHash: currentRefreshHash,
		})
		if err != nil || session.GetSessionId() != sessionID {
			t.Fatalf("winner hash: session=%d want %d err=%v", session.GetSessionId(), sessionID, err)
		}
	})
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := auth.LogoutUserSessions(ctx, &authpb.LogoutUserSessionsRequest{UserId: userID})
		if err != nil {
			t.Fatalf("LogoutUserSessions: %v", err)
		}
		if out.GetAffected() == 0 {
			t.Fatalf("LogoutUserSessions: affected=0 want >0")
		}
	}
	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		_, err := auth.GetSessionByRefreshTokenHash(ctx, &authpb.GetSessionByRefreshTokenHashRequest{
			RefreshTokenHash: currentRefreshHash,
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("GetSessionByRefreshTokenHash(after logout): code=%v err=%v want %v", status.Code(err), err, codes.NotFound)
		}
	}

	// -----------------------------------------------------------------------------
	// Idempotency — Acquire/Complete/Fail
	// -----------------------------------------------------------------------------

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		requestCtx := idemRequestContext("complete-" + suffix)
		key := "smoke_key_" + suffix
		scope := "smoke.scope"
		hash := "hash-1"

		out1, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(1): %v", err)
		}
		if out1.GetStatus() != idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED {
			t.Fatalf("AcquireIdempotencyKey(1): status=%v want %v", out1.GetStatus(), idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED)
		}

		out2, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(2): %v", err)
		}
		if out2.GetStatus() != idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_IN_PROGRESS {
			t.Fatalf("AcquireIdempotencyKey(2): status=%v want %v", out2.GetStatus(), idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_IN_PROGRESS)
		}

		cached, err := structpb.NewStruct(map[string]any{"ok": true, "id": float64(123)})
		if err != nil {
			t.Fatalf("structpb.NewStruct: %v", err)
		}
		_, err = idem.CompleteIdempotencyKey(ctx, &idempotencypb.CompleteIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			ResponseJson:   cached,
		})
		if err != nil {
			t.Fatalf("CompleteIdempotencyKey: %v", err)
		}

		out3, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        idemRequestContext("complete-readback-" + suffix),
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(3): %v", err)
		}
		if out3.GetStatus() != idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED {
			t.Fatalf("AcquireIdempotencyKey(3): status=%v want %v", out3.GetStatus(), idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED)
		}
		if out3.GetCachedResponse() == nil || out3.GetCachedResponse().AsMap()["ok"] != true {
			t.Fatalf("AcquireIdempotencyKey(3): cached_response missing/invalid: %v", out3.GetCachedResponse())
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		requestCtx := idemRequestContext("fail-" + suffix)
		key := "smoke_key_fail_" + suffix
		scope := "smoke.scope"
		hash := "hash-fail"

		_, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(fail/1): %v", err)
		}
		_, err = idem.FailIdempotencyKey(ctx, &idempotencypb.FailIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			ErrorMessage:   "smoke error",
		})
		if err != nil {
			t.Fatalf("FailIdempotencyKey: %v", err)
		}
		out, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        idemRequestContext("fail-readback-" + suffix),
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(fail/2): %v", err)
		}
		if out.GetStatus() != idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED {
			t.Fatalf("AcquireIdempotencyKey(fail/2): status=%v want %v", out.GetStatus(), idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED)
		}
		if out.GetCachedResponse() == nil {
			t.Fatalf("AcquireIdempotencyKey(fail/2): cached_response is nil")
		}
		if out.GetCachedResponse().AsMap()["error_message"] == "" {
			t.Fatalf("AcquireIdempotencyKey(fail/2): cached_response.error_message missing: %v", out.GetCachedResponse())
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		requestCtx := idemRequestContext("hash-mismatch-" + suffix)
		key := "smoke_key_hash_mismatch_" + suffix
		scope := "smoke.scope"

		_, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    "hash-aaa",
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(hash/1): %v", err)
		}
		out, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    "hash-bbb",
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(hash/2): %v", err)
		}
		if out.GetStatus() != idempotencypb.AcquireStatus_ACQUIRE_STATUS_HASH_MISMATCH {
			t.Fatalf("AcquireIdempotencyKey(hash/2): status=%v want %v", out.GetStatus(), idempotencypb.AcquireStatus_ACQUIRE_STATUS_HASH_MISMATCH)
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		requestCtx := idemRequestContext("release-" + suffix)
		key := "smoke_key_release_" + suffix
		scope := "smoke.scope"
		hash := "hash-release"

		_, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(release/1): %v", err)
		}
		_, err = idem.ReleaseIdempotencyKey(ctx, &idempotencypb.ReleaseIdempotencyKeyRequest{
			Context:        requestCtx,
			Scope:          scope,
			IdempotencyKey: key,
			ErrorMessage:   "retryable smoke error",
		})
		if err != nil {
			t.Fatalf("ReleaseIdempotencyKey: %v", err)
		}
		out, err := idem.AcquireIdempotencyKey(ctx, &idempotencypb.AcquireIdempotencyKeyRequest{
			Context:        idemRequestContext("release-reacquire-" + suffix),
			Scope:          scope,
			IdempotencyKey: key,
			RequestHash:    hash,
			TtlSeconds:     60,
		})
		if err != nil {
			t.Fatalf("AcquireIdempotencyKey(release/2): %v", err)
		}
		if out.GetStatus() != idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED {
			t.Fatalf("AcquireIdempotencyKey(release/2): status=%v want %v", out.GetStatus(), idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED)
		}
	}

	// -----------------------------------------------------------------------------
	// Media — CreateRecording/CreateReplaySession (persist + update succeeds)
	// -----------------------------------------------------------------------------

	{
		old := time.Date(2001, 2, 3, 10, 0, 0, 0, time.UTC)

		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := media.CreateRecording(ctx, &mediapb.CreateRecordingRequest{
			DvrId:           dvrID,
			CameraId:        cameraID,
			UserId:          userID,
			RecordingType:   commonpb.RecordingType_RECORDING_TYPE_MANUAL,
			StartTime:       timestamppb.New(old),
			EndTime:         timestamppb.New(old.Add(5 * time.Second)),
			DurationSeconds: 5,
			// Force server-side convention/backfill (ADR 0003).
			FileName: "",
			FilePath: "",
		})
		if err != nil {
			t.Fatalf("CreateRecording: %v", err)
		}
		recID := out.GetRecording().GetId()
		if recID == 0 {
			t.Fatalf("CreateRecording: id=0")
		}
		if want := fmt.Sprintf("recording_%d.dav", recID); out.GetRecording().GetFileName() != want {
			t.Fatalf("CreateRecording: file_name=%q want %q", out.GetRecording().GetFileName(), want)
		}
		if out.GetRecording().GetFilePath() == "" {
			t.Fatalf("CreateRecording: missing file_path")
		}
		if !strings.HasPrefix(out.GetRecording().GetFilePath(), "recordings/") {
			t.Fatalf("CreateRecording: file_path=%q want prefix recordings/", out.GetRecording().GetFilePath())
		}
		if strings.Contains(out.GetRecording().GetFilePath(), "2001") {
			t.Fatalf("CreateRecording: file_path=%q must not be based on start_time (year=2001)", out.GetRecording().GetFilePath())
		}
		if !strings.HasSuffix(out.GetRecording().GetFilePath(), out.GetRecording().GetFileName()) {
			t.Fatalf("CreateRecording: file_path=%q must end with file_name=%q", out.GetRecording().GetFilePath(), out.GetRecording().GetFileName())
		}

		st := commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED
		_, err = media.UpdateRecording(ctx, &mediapb.UpdateRecordingRequest{
			RecordingId: recID,
			Status:      &st,
		})
		if err != nil {
			t.Fatalf("UpdateRecording: %v", err)
		}
	}

	{
		old := time.Date(2001, 2, 3, 10, 0, 0, 0, time.UTC)

		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		out, err := media.CreateReplaySession(ctx, &mediapb.CreateReplaySessionRequest{
			DvrId:     dvrID,
			CameraId:  cameraID,
			UserId:    userID,
			StartTime: timestamppb.New(old),
			EndTime:   timestamppb.New(old.Add(10 * time.Second)),
			// Force server-side convention/backfill (ADR 0003).
			FileName: "",
			FilePath: "",
		})
		if err != nil {
			t.Fatalf("CreateReplaySession: %v", err)
		}
		replayID := out.GetReplaySession().GetId()
		if replayID == 0 {
			t.Fatalf("CreateReplaySession: id=0")
		}
		if want := fmt.Sprintf("replay_%d.dav", replayID); out.GetReplaySession().GetFileName() != want {
			t.Fatalf("CreateReplaySession: file_name=%q want %q", out.GetReplaySession().GetFileName(), want)
		}
		if out.GetReplaySession().GetFilePath() == "" {
			t.Fatalf("CreateReplaySession: missing file_path")
		}
		if !strings.HasPrefix(out.GetReplaySession().GetFilePath(), "replays/") {
			t.Fatalf("CreateReplaySession: file_path=%q want prefix replays/", out.GetReplaySession().GetFilePath())
		}
		if strings.Contains(out.GetReplaySession().GetFilePath(), "2001") {
			t.Fatalf("CreateReplaySession: file_path=%q must not be based on start_time (year=2001)", out.GetReplaySession().GetFilePath())
		}
		if !strings.HasSuffix(out.GetReplaySession().GetFilePath(), out.GetReplaySession().GetFileName()) {
			t.Fatalf("CreateReplaySession: file_path=%q must end with file_name=%q", out.GetReplaySession().GetFilePath(), out.GetReplaySession().GetFileName())
		}

		st := commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED
		_, err = media.UpdateReplaySession(ctx, &mediapb.UpdateReplaySessionRequest{
			ReplaySessionId: replayID,
			Status:          &st,
		})
		if err != nil {
			t.Fatalf("UpdateReplaySession: %v", err)
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		streamID := fmt.Sprintf("camera-%d", cameraID)
		createResp, err := media.CreateLiveStreamSession(ctx, &mediapb.CreateLiveStreamSessionRequest{
			DvrId:      dvrID,
			CameraId:   cameraID,
			UserId:     userID,
			StreamId:   &streamID,
			TtlSeconds: 90,
		})
		if err != nil {
			t.Fatalf("CreateLiveStreamSession: %v", err)
		}
		sessionID := createResp.GetLiveStreamSession().GetSessionId()
		if sessionID == 0 {
			t.Fatalf("CreateLiveStreamSession: session_id=0")
		}
		if createResp.GetLiveStreamSession().GetStreamId() != streamID {
			t.Fatalf("CreateLiveStreamSession: stream_id=%q want %q", createResp.GetLiveStreamSession().GetStreamId(), streamID)
		}

		countResp, err := media.CountActiveLiveStreamSessionsByCamera(ctx, &mediapb.CountActiveLiveStreamSessionsByCameraRequest{
			CameraId: cameraID,
		})
		if err != nil {
			t.Fatalf("CountActiveLiveStreamSessionsByCamera(create): %v", err)
		}
		if countResp.GetActiveSessions() != 1 {
			t.Fatalf("CountActiveLiveStreamSessionsByCamera(create): count=%d want 1", countResp.GetActiveSessions())
		}

		renewedStreamID := streamID + "-renewed"
		renewResp, err := media.RenewLiveStreamSession(ctx, &mediapb.RenewLiveStreamSessionRequest{
			SessionId:  sessionID,
			StreamId:   &renewedStreamID,
			TtlSeconds: 120,
		})
		if err != nil {
			t.Fatalf("RenewLiveStreamSession: %v", err)
		}
		if renewResp.GetLiveStreamSession().GetSessionId() != sessionID {
			t.Fatalf("RenewLiveStreamSession: session_id=%d want %d", renewResp.GetLiveStreamSession().GetSessionId(), sessionID)
		}
		if renewResp.GetLiveStreamSession().GetStreamId() != renewedStreamID {
			t.Fatalf("RenewLiveStreamSession: stream_id=%q want %q", renewResp.GetLiveStreamSession().GetStreamId(), renewedStreamID)
		}

		deleteResp, err := media.DeleteLiveStreamSession(ctx, &mediapb.DeleteLiveStreamSessionRequest{
			SessionId: sessionID,
		})
		if err != nil {
			t.Fatalf("DeleteLiveStreamSession: %v", err)
		}
		if !deleteResp.GetDeleted() {
			t.Fatalf("DeleteLiveStreamSession: deleted=false want true")
		}
		if deleteResp.GetLiveStreamSession().GetSessionId() != sessionID {
			t.Fatalf("DeleteLiveStreamSession: session_id=%d want %d", deleteResp.GetLiveStreamSession().GetSessionId(), sessionID)
		}

		countResp, err = media.CountActiveLiveStreamSessionsByCamera(ctx, &mediapb.CountActiveLiveStreamSessionsByCameraRequest{
			CameraId: cameraID,
		})
		if err != nil {
			t.Fatalf("CountActiveLiveStreamSessionsByCamera(delete): %v", err)
		}
		if countResp.GetActiveSessions() != 0 {
			t.Fatalf("CountActiveLiveStreamSessionsByCamera(delete): count=%d want 0", countResp.GetActiveSessions())
		}
	}

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()

		resourceType := "camera"
		first, err := system.UpsertSystemAlert(ctx, &systempb.UpsertSystemAlertRequest{
			AlertType:    "CAMERA_OFFLINE",
			Severity:     systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH,
			Title:        "Camera offline",
			Message:      "camera lost signal",
			Source:       "vms-engine",
			ResourceType: &resourceType,
			ResourceId:   &cameraID,
		})
		if err != nil {
			t.Fatalf("UpsertSystemAlert(create): %v", err)
		}
		if first.GetDeduplicated() {
			t.Fatalf("UpsertSystemAlert(create): deduplicated=true want false")
		}
		alertID := first.GetAlert().GetId()
		if alertID == 0 {
			t.Fatalf("UpsertSystemAlert(create): id=0")
		}

		second, err := system.UpsertSystemAlert(ctx, &systempb.UpsertSystemAlertRequest{
			AlertType:    "CAMERA_OFFLINE",
			Severity:     systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL,
			Title:        "Camera still offline",
			Message:      "camera still offline after retry",
			Source:       "vms-engine",
			ResourceType: &resourceType,
			ResourceId:   &cameraID,
		})
		if err != nil {
			t.Fatalf("UpsertSystemAlert(dedup): %v", err)
		}
		if !second.GetDeduplicated() {
			t.Fatalf("UpsertSystemAlert(dedup): deduplicated=false want true")
		}
		if second.GetAlert().GetId() != alertID {
			t.Fatalf("UpsertSystemAlert(dedup): id=%d want %d", second.GetAlert().GetId(), alertID)
		}
		if second.GetAlert().GetSeverity() != systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_CRITICAL {
			t.Fatalf("UpsertSystemAlert(dedup): severity=%v want critical", second.GetAlert().GetSeverity())
		}

		resolved := false
		listResp, err := system.ListSystemAlerts(ctx, &systempb.ListSystemAlertsRequest{
			Resolved:     &resolved,
			ResourceType: &resourceType,
			ResourceId:   &cameraID,
			Limit:        10,
		})
		if err != nil {
			t.Fatalf("ListSystemAlerts: %v", err)
		}
		if len(listResp.GetItems()) != 1 {
			t.Fatalf("ListSystemAlerts: items=%d want 1", len(listResp.GetItems()))
		}

		ackResp, err := system.AcknowledgeSystemAlert(ctx, &systempb.AcknowledgeSystemAlertRequest{
			AlertId:        alertID,
			AcknowledgedBy: &userID,
		})
		if err != nil {
			t.Fatalf("AcknowledgeSystemAlert: %v", err)
		}
		if !ackResp.GetUpdated() || !ackResp.GetAlert().GetAcknowledged() {
			t.Fatalf("AcknowledgeSystemAlert: updated=%v acknowledged=%v want true/true", ackResp.GetUpdated(), ackResp.GetAlert().GetAcknowledged())
		}

		resolveResp, err := system.ResolveSystemAlert(ctx, &systempb.ResolveSystemAlertRequest{AlertId: alertID})
		if err != nil {
			t.Fatalf("ResolveSystemAlert: %v", err)
		}
		if !resolveResp.GetUpdated() || !resolveResp.GetAlert().GetResolved() {
			t.Fatalf("ResolveSystemAlert: updated=%v resolved=%v want true/true", resolveResp.GetUpdated(), resolveResp.GetAlert().GetResolved())
		}
	}

	// -----------------------------------------------------------------------------
	// Cleanup (order matters because of FKs)
	// -----------------------------------------------------------------------------

	{
		ctx, cancel := rpcCtx(10 * time.Second)
		defer cancel()
		_, _ = iam.DeleteUser(ctx, &iampb.DeleteUserRequest{UserId: userID})
		_, _ = iam.DeleteRolePermission(ctx, &iampb.DeleteRolePermissionRequest{RolePermissionId: rolePermID})
		_, _ = iam.DeleteRole(ctx, &iampb.DeleteRoleRequest{RoleId: roleID})
		_, _ = iam.DeletePermission(ctx, &iampb.DeletePermissionRequest{PermissionId: permissionID})

		_, _ = catalog.DeleteCamera(ctx, &catalogpb.DeleteCameraRequest{CameraId: cameraID})
		_, _ = catalog.DeleteDvr(ctx, &catalogpb.DeleteDvrRequest{DvrId: dvrID})
	}
}

func dial(addr string, timeout time.Duration) (*grpc.ClientConn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return grpc.DialContext(ctx, addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
	)
}

func waitForServing(conn *grpc.ClientConn, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	cli := grpc_health_v1.NewHealthClient(conn)
	for time.Now().Before(deadline) {
		ctx, cancel := rpcCtx(2 * time.Second)
		resp, err := cli.Check(ctx, &grpc_health_v1.HealthCheckRequest{})
		cancel()
		if err == nil && resp.GetStatus() == grpc_health_v1.HealthCheckResponse_SERVING {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("timeout waiting for health SERVING")
}

func rpcCtx(timeout time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), timeout)
}

func idemRequestContext(name string) *commonpb.RequestContext {
	return &commonpb.RequestContext{
		RequestId:     "smoke-idem-" + name,
		CorrelationId: "smoke-idem-corr-" + name,
	}
}

var ipSeq uint32

func nextIPv4() string {
	n := atomic.AddUint32(&ipSeq, 1)
	// 10.0.0.1..254 (good enough for smoke tests)
	oct := (n % 254) + 1
	return fmt.Sprintf("10.0.0.%d", oct)
}

func randomHex(t *testing.T, nBytes int) string {
	t.Helper()
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return hex.EncodeToString(b)
}
