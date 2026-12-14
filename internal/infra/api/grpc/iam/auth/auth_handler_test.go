package auth

import (
	"context"
	"testing"
	"time"

	usecaseauth "github.com/macielcr7/vms-database/internal/application/usecase/iam/auth"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type activityCounter struct {
	filter portsiam.UserActivityLogListFilter
}

func (c *activityCounter) CountUserActivityLogs(_ context.Context, filter portsiam.UserActivityLogListFilter) (uint64, error) {
	c.filter = filter
	return 7, nil
}

func TestCountActivityLogsValidatesAndPropagatesTime(t *testing.T) {
	counter := &activityCounter{}
	h := &AuthHandler{ucCountAuditLogs: usecaseauth.CountUserActivityLogsUseCase{Repo: counter}}
	req := &authpb.CountUserActivityLogsRequest{Action: " auth.sso.denied ", CreatedSince: timestamppb.Now()}
	resp, err := h.CountUserActivityLogs(context.Background(), req)
	if err != nil || resp.GetTotal() != 7 || counter.filter.Action != "auth.sso.denied" || !counter.filter.CreatedSince.Equal(req.CreatedSince.AsTime()) {
		t.Fatalf("filter=%+v err=%v", counter.filter, err)
	}
	req.CreatedSince.Nanos = -1
	if _, err := h.CountUserActivityLogs(context.Background(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid timestamp: %v", err)
	}
}

func TestAuthHandler_Validate(t *testing.T) {
	h := NewAuthHandler(nil, nil, nil, nil, nil, nil, nil)

	_, err := h.AuthenticateUser(context.Background(), &authpb.AuthenticateUserRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.AuthenticateServiceAccount(context.Background(), &authpb.AuthenticateServiceAccountRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.CreateSession(context.Background(), &authpb.CreateSessionRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.GetSessionByRefreshTokenHash(context.Background(), &authpb.GetSessionByRefreshTokenHashRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.GetSessionById(context.Background(), &authpb.GetSessionByIdRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.RotateSessionRefreshToken(context.Background(), &authpb.RotateSessionRefreshTokenRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.LogoutSession(context.Background(), &authpb.LogoutSessionRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.LogoutUserSessions(context.Background(), &authpb.LogoutUserSessionsRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.CreateUserActivityLog(context.Background(), &authpb.CreateUserActivityLogRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.ListUserActivityLogs(context.Background(), &authpb.ListUserActivityLogsRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.GetLoginLockoutState(context.Background(), &authpb.GetLoginLockoutStateRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.RegisterLoginFailure(context.Background(), &authpb.RegisterLoginFailureRequest{
		Now: timestamppb.New(time.Now().UTC()),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}

	_, err = h.ClearLoginLockoutState(context.Background(), &authpb.ClearLoginLockoutStateRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid argument, got %v", err)
	}
}
