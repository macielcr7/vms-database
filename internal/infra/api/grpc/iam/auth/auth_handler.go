package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	usecaseauth "github.com/macielcr7/vms-database/internal/application/usecase/iam/auth"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type AuthHandler struct {
	authpb.UnimplementedVmsDatabaseAuthServiceServer
	serviceAccounts     portsiam.ServiceAccountRepository
	ucAuthenticate      usecaseauth.AuthenticateUserUseCase
	ucAuthenticateSvc   usecaseauth.AuthenticateServiceAccountUseCase
	ucGetLoginLockout   usecaseauth.GetLoginLockoutStateUseCase
	ucRegisterFailure   usecaseauth.RegisterLoginFailureUseCase
	ucClearLoginLockout usecaseauth.ClearLoginLockoutStateUseCase
	ucCreateSess        usecaseauth.CreateSessionUseCase
	ucGetSessByID       usecaseauth.GetSessionByIDUseCase
	ucGetSess           usecaseauth.GetSessionByRefreshTokenHashUseCase
	ucRotateSess        usecaseauth.RotateSessionRefreshTokenUseCase
	ucLogoutSession     usecaseauth.LogoutSessionUseCase
	ucLogoutSess        usecaseauth.LogoutUserSessionsUseCase
	ucCreateAuditLog    usecaseauth.CreateUserActivityLogUseCase
	ucListAuditLogs     usecaseauth.ListUserActivityLogsUseCase
	ucListAuditLogPage  usecaseauth.ListUserActivityLogsPageUseCase
	ucCountAuditLogs    usecaseauth.CountUserActivityLogsUseCase
}

func NewAuthHandler(
	usersRepo portsiam.UserRepository,
	serviceAccountsRepo portsiam.ServiceAccountRepository,
	sessionsRepo portsiam.SessionRepository,
	loginLockoutRepo portsiam.LoginLockoutRepository,
	activityLogRepo portsiam.ActivityLogRepository,
	hasher portssecurity.PasswordHasher,
	clock portstime.Clock,
) *AuthHandler {
	var countAuditLogs usecaseauth.CountUserActivityLogsUseCase
	if repo, ok := activityLogRepo.(interface {
		CountUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter) (uint64, error)
	}); ok {
		countAuditLogs = usecaseauth.CountUserActivityLogsUseCase{Repo: repo}
	}

	return &AuthHandler{
		serviceAccounts:     serviceAccountsRepo,
		ucAuthenticate:      usecaseauth.AuthenticateUserUseCase{Users: usersRepo, Hasher: hasher},
		ucAuthenticateSvc:   usecaseauth.AuthenticateServiceAccountUseCase{ServiceAccounts: serviceAccountsRepo, Hasher: hasher},
		ucGetLoginLockout:   usecaseauth.GetLoginLockoutStateUseCase{Repo: loginLockoutRepo},
		ucRegisterFailure:   usecaseauth.RegisterLoginFailureUseCase{Repo: loginLockoutRepo},
		ucClearLoginLockout: usecaseauth.ClearLoginLockoutStateUseCase{Repo: loginLockoutRepo},
		ucCreateSess:        usecaseauth.CreateSessionUseCase{Sessions: sessionsRepo},
		ucGetSessByID:       usecaseauth.GetSessionByIDUseCase{Sessions: sessionsRepo, Clock: clock},
		ucGetSess:           usecaseauth.GetSessionByRefreshTokenHashUseCase{Sessions: sessionsRepo, Clock: clock},
		ucRotateSess:        usecaseauth.RotateSessionRefreshTokenUseCase{Sessions: sessionsRepo},
		ucLogoutSession:     usecaseauth.LogoutSessionUseCase{Sessions: sessionsRepo},
		ucLogoutSess:        usecaseauth.LogoutUserSessionsUseCase{Sessions: sessionsRepo},
		ucCreateAuditLog:    usecaseauth.CreateUserActivityLogUseCase{Repo: activityLogRepo},
		ucListAuditLogs:     usecaseauth.ListUserActivityLogsUseCase{Repo: activityLogRepo},
		ucListAuditLogPage:  usecaseauth.ListUserActivityLogsPageUseCase{Repo: activityLogRepo},
		ucCountAuditLogs:    countAuditLogs,
	}
}

const serviceAccountSessionMask uint64 = 1 << 63

func encodeServiceAccountSessionID(serviceAccountID uint64) uint64 {
	if serviceAccountID == 0 {
		return 0
	}
	return serviceAccountSessionMask | serviceAccountID
}

func decodeServiceAccountSessionID(sessionID uint64) (uint64, bool) {
	if sessionID == 0 || sessionID&serviceAccountSessionMask == 0 {
		return 0, false
	}
	return sessionID & ^serviceAccountSessionMask, true
}

func (h *AuthHandler) AuthenticateServiceAccount(ctx context.Context, req *authpb.AuthenticateServiceAccountRequest) (*authpb.AuthenticateServiceAccountResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	out, err := h.ucAuthenticateSvc.Execute(ctx, usecaseauth.AuthenticateServiceAccountInput{
		ClientID:     req.GetClientId(),
		ClientSecret: req.GetClientSecret(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) || errors.Is(err, usecaseauth.ErrInvalidCredentials) {
			return nil, status.Error(codes.Unauthenticated, "invalid credentials")
		}
		if errors.Is(err, usecaseauth.ErrUserInactive) {
			return nil, status.Error(codes.FailedPrecondition, "service account inactive")
		}
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.AuthenticateServiceAccountResponse{
		ServiceAccountId: out.ServiceAccountID,
		ClientId:         out.ClientID,
		RoleId:           out.RoleID,
	}, nil
}

func (h *AuthHandler) Register(s *grpc.Server) {
	authpb.RegisterVmsDatabaseAuthServiceServer(s, h)
}

func (h *AuthHandler) AuthenticateUser(ctx context.Context, req *authpb.AuthenticateUserRequest) (*authpb.AuthenticateUserResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	uoe := strings.TrimSpace(req.UsernameOrEmail)
	if uoe == "" {
		return nil, status.Error(codes.InvalidArgument, "username_or_email is required")
	}
	if req.Password == "" {
		return nil, status.Error(codes.InvalidArgument, "password is required")
	}

	out, err := h.ucAuthenticate.Execute(ctx, usecaseauth.AuthenticateUserInput{
		UsernameOrEmail: uoe,
		Password:        req.Password,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) || errors.Is(err, usecaseauth.ErrInvalidCredentials) {
			return nil, status.Error(codes.Unauthenticated, "invalid credentials")
		}
		if errors.Is(err, usecaseauth.ErrUserInactive) {
			return nil, status.Error(codes.FailedPrecondition, "user inactive")
		}
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.AuthenticateUserResponse{
		UserId:              out.UserID,
		RoleId:              out.RoleID,
		CondominiumId:       out.CondominiumID,
		ForcePasswordChange: out.ForcePasswordChange,
		AuthGeneration:      out.AuthGeneration,
	}, nil
}

func (h *AuthHandler) GetLoginLockoutState(ctx context.Context, req *authpb.GetLoginLockoutStateRequest) (*authpb.GetLoginLockoutStateResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	now := grpcshared.FromTimestamp(req.GetNow())
	if now.IsZero() {
		return nil, status.Error(codes.InvalidArgument, "now is required")
	}

	out, err := h.ucGetLoginLockout.Execute(ctx, usecaseauth.GetLoginLockoutStateInput{
		UsernameOrEmail: req.GetUsernameOrEmail(),
		IPAddress:       req.GetIpAddress(),
		Now:             now,
	})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.GetLoginLockoutStateResponse{State: mapLoginLockoutState(out.Lockout, now)}, nil
}

func (h *AuthHandler) RegisterLoginFailure(ctx context.Context, req *authpb.RegisterLoginFailureRequest) (*authpb.RegisterLoginFailureResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	now := grpcshared.FromTimestamp(req.GetNow())
	if now.IsZero() {
		return nil, status.Error(codes.InvalidArgument, "now is required")
	}
	policy := req.GetPolicy()
	if policy == nil {
		return nil, status.Error(codes.InvalidArgument, "policy is required")
	}

	out, err := h.ucRegisterFailure.Execute(ctx, usecaseauth.RegisterLoginFailureInput{
		UsernameOrEmail:    req.GetUsernameOrEmail(),
		IPAddress:          req.GetIpAddress(),
		Now:                now,
		Threshold:          policy.GetThreshold(),
		WindowSeconds:      policy.GetWindowSeconds(),
		BaseLockoutSeconds: policy.GetBaseLockoutSeconds(),
		MaxLockoutSeconds:  policy.GetMaxLockoutSeconds(),
	})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.RegisterLoginFailureResponse{
		State:            mapLoginLockoutState(out.Lockout, now),
		LockoutTriggered: out.LockoutTriggered,
	}, nil
}

func (h *AuthHandler) ClearLoginLockoutState(ctx context.Context, req *authpb.ClearLoginLockoutStateRequest) (*authpb.ClearLoginLockoutStateResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	cleared, err := h.ucClearLoginLockout.Execute(ctx, usecaseauth.ClearLoginLockoutStateInput{
		UsernameOrEmail: req.GetUsernameOrEmail(),
		IPAddress:       req.GetIpAddress(),
	})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.ClearLoginLockoutStateResponse{Cleared: cleared}, nil
}

func (h *AuthHandler) CreateSession(ctx context.Context, req *authpb.CreateSessionRequest) (*authpb.CreateSessionResponse, error) {
	id, err := h.createSession(ctx, req, 0)
	if err != nil {
		return nil, err
	}
	return &authpb.CreateSessionResponse{SessionId: id}, nil
}

func (h *AuthHandler) CreateSessionForGeneration(ctx context.Context, req *authpb.CreateSessionForGenerationRequest) (*authpb.CreateSessionForGenerationResponse, error) {
	generation := req.GetAuthGeneration()
	if generation == 0 {
		return nil, status.Error(codes.InvalidArgument, "auth_generation is required")
	}
	id, err := h.createSession(ctx, req.GetSession(), generation)
	if err != nil {
		return nil, err
	}
	return &authpb.CreateSessionForGenerationResponse{SessionId: id}, nil
}

func (h *AuthHandler) createSession(ctx context.Context, req *authpb.CreateSessionRequest, generation uint64) (uint64, error) {
	if req == nil {
		return 0, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.UserId == 0 {
		return 0, status.Error(codes.InvalidArgument, "user_id is required")
	}
	if strings.TrimSpace(req.RefreshTokenHash) == "" {
		return 0, status.Error(codes.InvalidArgument, "refresh_token_hash is required")
	}
	expiresAt := grpcshared.FromTimestamp(req.ExpiresAt)
	if expiresAt.IsZero() {
		return 0, status.Error(codes.InvalidArgument, "expires_at is required")
	}

	id, err := h.ucCreateSess.Execute(ctx, usecaseauth.CreateSessionInput{
		UserID:           req.UserId,
		AuthGeneration:   generation,
		RefreshTokenHash: req.RefreshTokenHash,
		ExpiresAt:        expiresAt,
		IPAddress:        req.IpAddress,
		UserAgent:        req.UserAgent,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return 0, status.Error(codes.AlreadyExists, "refresh token already exists")
		}
		if errors.Is(err, portsiam.ErrSessionAuthorizationChanged) {
			return 0, status.Error(codes.Unauthenticated, "user authorization changed")
		}
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return 0, grpcshared.InvalidArgument(err)
		}
		return 0, status.Error(codes.Internal, err.Error())
	}

	return id, nil
}

func (h *AuthHandler) GetSessionByRefreshTokenHash(ctx context.Context, req *authpb.GetSessionByRefreshTokenHashRequest) (*authpb.GetSessionByRefreshTokenHashResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	hash := strings.TrimSpace(req.RefreshTokenHash)
	if hash == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token_hash is required")
	}

	sess, err := h.ucGetSess.Execute(ctx, usecaseauth.GetSessionByRefreshTokenHashInput{RefreshTokenHash: hash})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) || errors.Is(err, usecaseauth.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "session not found")
		}
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.GetSessionByRefreshTokenHashResponse{
		ForcePasswordChange: &sess.ForcePasswordChange,
		SessionId:           sess.ID,
		UserId:              sess.UserID,
		RoleId:              sess.RoleID,
		CondominiumId:       sess.CondominiumID,
		IsActive:            sess.IsActive,
		ExpiresAt:           grpcshared.ToTimestamp(sess.ExpiresAt),
	}, nil
}

func (h *AuthHandler) GetSessionById(ctx context.Context, req *authpb.GetSessionByIdRequest) (*authpb.GetSessionByIdResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	if serviceAccountID, ok := decodeServiceAccountSessionID(req.GetSessionId()); ok {
		if h.serviceAccounts == nil {
			return nil, status.Error(codes.Internal, "service accounts repo unavailable")
		}
		item, err := h.serviceAccounts.Get(ctx, serviceAccountID)
		if err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "session not found")
			}
			return nil, status.Error(codes.Internal, err.Error())
		}
		return &authpb.GetSessionByIdResponse{
			SessionId: encodeServiceAccountSessionID(item.ID),
			UserId:    0,
			RoleId:    item.RoleID,
			IsActive:  item.Status == domainiam.EntityStatusActive,
			ExpiresAt: nil,
		}, nil
	}

	sess, err := h.ucGetSessByID.Execute(ctx, usecaseauth.GetSessionByIDInput{SessionID: req.GetSessionId()})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) || errors.Is(err, usecaseauth.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "session not found")
		}
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.GetSessionByIdResponse{
		ForcePasswordChange: &sess.ForcePasswordChange,
		SessionId:           sess.ID,
		UserId:              sess.UserID,
		RoleId:              sess.RoleID,
		CondominiumId:       sess.CondominiumID,
		IsActive:            sess.IsActive,
		ExpiresAt:           grpcshared.ToTimestamp(sess.ExpiresAt),
	}, nil
}

func (h *AuthHandler) RotateSessionRefreshToken(ctx context.Context, req *authpb.RotateSessionRefreshTokenRequest) (*authpb.RotateSessionRefreshTokenResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.SessionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	if strings.TrimSpace(req.RefreshTokenHash) == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token_hash is required")
	}
	expiresAt := grpcshared.FromTimestamp(req.ExpiresAt)
	if expiresAt.IsZero() {
		return nil, status.Error(codes.InvalidArgument, "expires_at is required")
	}

	updated, err := h.ucRotateSess.Execute(ctx, usecaseauth.RotateSessionRefreshTokenInput{
		SessionID:        req.SessionId,
		RefreshTokenHash: req.RefreshTokenHash,
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "refresh token already exists")
		}
		if errors.Is(err, portsiam.ErrSessionAuthorizationChanged) {
			return nil, status.Error(codes.Unauthenticated, "user authorization changed")
		}
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	return &authpb.RotateSessionRefreshTokenResponse{Updated: true}, nil
}

func (h *AuthHandler) RotateSessionRefreshTokenIfCurrent(ctx context.Context, req *authpb.RotateSessionRefreshTokenIfCurrentRequest) (*authpb.RotateSessionRefreshTokenIfCurrentResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	updated, err := h.ucRotateSess.ExecuteIfCurrent(ctx, usecaseauth.RotateSessionRefreshTokenInput{
		SessionID:        req.GetSessionId(),
		RefreshTokenHash: req.GetRefreshTokenHash(),
		ExpiresAt:        grpcshared.FromTimestamp(req.GetExpiresAt()),
	}, req.GetExpectedRefreshTokenHash())
	switch {
	case err == nil:
		return &authpb.RotateSessionRefreshTokenIfCurrentResponse{Updated: updated}, nil
	case errors.Is(err, portscommon.ErrConflict):
		return nil, status.Error(codes.AlreadyExists, "refresh token already exists")
	case errors.Is(err, usecaseauth.ErrInvalidInput):
		return nil, grpcshared.InvalidArgument(err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, status.FromContextError(err).Err()
	default:
		return nil, status.Error(codes.Internal, "could not rotate the refresh token")
	}
}

func (h *AuthHandler) LogoutUserSessions(ctx context.Context, req *authpb.LogoutUserSessionsRequest) (*authpb.LogoutUserSessionsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.UserId == 0 {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	affected, err := h.ucLogoutSess.Execute(ctx, usecaseauth.LogoutUserSessionsInput{UserID: req.UserId})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &authpb.LogoutUserSessionsResponse{Affected: affected}, nil
}

func (h *AuthHandler) LogoutSession(ctx context.Context, req *authpb.LogoutSessionRequest) (*authpb.LogoutSessionResponse, error) {
	if req == nil || req.SessionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	loggedOut, err := h.ucLogoutSession.Execute(ctx, usecaseauth.LogoutSessionInput{SessionID: req.SessionId})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.LogoutSessionResponse{LoggedOut: loggedOut}, nil
}

func (h *AuthHandler) CreateUserActivityLog(ctx context.Context, req *authpb.CreateUserActivityLogRequest) (*authpb.CreateUserActivityLogResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	logID, err := h.ucCreateAuditLog.Execute(ctx, usecaseauth.CreateUserActivityLogInput{
		UserID:       req.GetUserId(),
		Action:       req.GetAction(),
		ResourceType: req.GetResourceType(),
		ResourceID:   req.GetResourceId(),
		DetailsJSON:  req.GetDetailsJson(),
		IPAddress:    req.GetIpAddress(),
		UserAgent:    req.GetUserAgent(),
		SessionID:    req.GetSessionId(),
	})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.CreateUserActivityLogResponse{LogId: logID}, nil
}

func (h *AuthHandler) ListUserActivityLogs(ctx context.Context, req *authpb.ListUserActivityLogsRequest) (*authpb.ListUserActivityLogsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, total, err := h.ucListAuditLogs.Execute(ctx, usecaseauth.ListUserActivityLogsInput{
		UserID:  req.GetUserId(),
		Action:  req.GetAction(),
		Page:    req.GetPage(),
		PerPage: req.GetPerPage(),
	})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.ListUserActivityLogsResponse{
		Items: mapUserActivityLogs(items),
		Total: total,
	}, nil
}

// ListUserActivityLogsPage returns logs in descending creation time and ID order.
func (h *AuthHandler) ListUserActivityLogsPage(ctx context.Context, req *authpb.ListUserActivityLogsPageRequest) (*authpb.ListUserActivityLogsPageResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	var before *portsiam.UserActivityLogCursor
	if cursor := req.GetBefore(); cursor != nil {
		if err := cursor.GetCreatedAt().CheckValid(); err != nil {
			return nil, status.Error(codes.InvalidArgument, "valid cursor created_at is required")
		}
		before = &portsiam.UserActivityLogCursor{CreatedAt: grpcshared.FromTimestamp(cursor.GetCreatedAt()), LogID: cursor.GetLogId()}
	}
	items, next, err := h.ucListAuditLogPage.Execute(ctx, portsiam.UserActivityLogListFilter{
		UserID: req.GetUserId(), Action: req.GetAction(),
	}, before)
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	resp := &authpb.ListUserActivityLogsPageResponse{Items: mapUserActivityLogs(items)}
	if next != nil {
		resp.Next = &authpb.UserActivityLogCursor{CreatedAt: timestamppb.New(next.CreatedAt), LogId: next.LogID}
	}
	return resp, nil
}

func mapUserActivityLogs(items []portsiam.UserActivityLog) []*authpb.UserActivityLog {
	out := make([]*authpb.UserActivityLog, 0, len(items))
	for _, item := range items {
		out = append(out, &authpb.UserActivityLog{
			Id:           item.ID,
			UserId:       item.UserID,
			Action:       item.Action,
			ResourceType: item.ResourceType,
			ResourceId:   item.ResourceID,
			DetailsJson:  item.DetailsJSON,
			IpAddress:    item.IPAddress,
			UserAgent:    item.UserAgent,
			SessionId:    item.SessionID,
			CreatedAt:    grpcshared.ToTimestamp(item.CreatedAt),
		})
	}

	return out
}

func (h *AuthHandler) CountUserActivityLogs(ctx context.Context, req *authpb.CountUserActivityLogsRequest) (*authpb.CountUserActivityLogsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	var since time.Time
	if ts := req.GetCreatedSince(); ts != nil {
		if ts.CheckValid() != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid created_since")
		}
		since = ts.AsTime()
	}
	total, err := h.ucCountAuditLogs.Execute(ctx, usecaseauth.CountUserActivityLogsInput{
		UserID:       req.GetUserId(),
		Action:       req.GetAction(),
		CreatedSince: since,
	})
	if err != nil {
		if errors.Is(err, usecaseauth.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &authpb.CountUserActivityLogsResponse{Total: total}, nil
}

func mapLoginLockoutState(lockout domainiam.AuthLoginLockout, now time.Time) *authpb.LoginLockoutState {
	state := &authpb.LoginLockoutState{
		Active:           lockout.IsLocked(now),
		FailuresInWindow: lockout.FailuresInWindow,
		LockoutLevel:     lockout.LockoutLevel,
	}
	if !lockout.LockedUntil.IsZero() {
		state.LockedUntil = timestamppb.New(lockout.LockedUntil.UTC())
	}
	retryAfter := lockout.RetryAfter(now)
	if retryAfter > 0 {
		state.RetryAfterSeconds = uint32(retryAfter.Round(time.Second) / time.Second)
		if state.RetryAfterSeconds == 0 {
			state.RetryAfterSeconds = 1
		}
	}
	return state
}
