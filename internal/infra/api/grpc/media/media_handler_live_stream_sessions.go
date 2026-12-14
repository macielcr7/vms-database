package media

import (
	"context"
	"errors"
	"strings"
	"time"

	usecaselivestreamsession "github.com/macielcr7/vms-database/internal/application/usecase/media/live_stream_session"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) CreateLiveStreamSession(ctx context.Context, req *mediapb.CreateLiveStreamSessionRequest) (*mediapb.CreateLiveStreamSessionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if err := h.ensureDvrInScope(ctx, req.GetContext(), req.GetDvrId()); err != nil {
		return nil, err
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}

	out, err := h.ucCreateLive.Execute(ctx, usecaselivestreamsession.CreateInput{
		DvrID:      req.GetDvrId(),
		CameraID:   req.GetCameraId(),
		UserID:     req.GetUserId(),
		StreamID:   req.GetStreamId(),
		TTLSeconds: req.GetTtlSeconds(),
	})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.CreateLiveStreamSessionResponse{
		LiveStreamSession: mapMediaLiveStreamSession(out),
	}, nil
}

func (h *MediaHandler) ListLiveStreamSessions(ctx context.Context, req *mediapb.ListLiveStreamSessionsRequest) (*mediapb.ListLiveStreamSessionsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	out, err := h.ucListLive.Execute(ctx, usecaselivestreamsession.ListInput{
		Filter: portsmedia.LiveStreamSessionListFilter{
			DvrID:         req.GetDvrId(),
			CameraID:      req.GetCameraId(),
			CondominiumID: condominiumID,
			OnlyActive:    req.GetOnlyActive(),
		},
		Pagination: portscommon.Pagination{
			Page:    int(req.GetPage()),
			PerPage: int(req.GetPerPage()),
			Sort:    "",
			Order:   "",
			Query:   "",
		},
	})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	items := make([]*mediapb.LiveStreamSession, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, mapMediaLiveStreamSession(item))
	}

	page := req.GetPage()
	if page == 0 {
		page = 1
	}
	perPage := req.GetPerPage()
	if perPage == 0 {
		perPage = 20
	}

	return &mediapb.ListLiveStreamSessionsResponse{
		Items:   items,
		Page:    page,
		PerPage: perPage,
		Total:   out.Total,
	}, nil
}

func (h *MediaHandler) GetLiveStreamSession(ctx context.Context, req *mediapb.GetLiveStreamSessionRequest) (*mediapb.GetLiveStreamSessionResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	session, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), session.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.GetLiveStreamSessionResponse{
		LiveStreamSession: mapMediaLiveStreamSession(session),
	}, nil
}

func (h *MediaHandler) RenewLiveStreamSession(ctx context.Context, req *mediapb.RenewLiveStreamSessionRequest) (*mediapb.RenewLiveStreamSessionResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	var streamID *string
	if req.StreamId != nil {
		value := strings.TrimSpace(req.GetStreamId())
		streamID = &value
	}
	current, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out, err := h.ucRenewLive.Execute(ctx, usecaselivestreamsession.RenewInput{
		SessionID:  req.GetSessionId(),
		StreamID:   streamID,
		TTLSeconds: req.GetTtlSeconds(),
	})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.RenewLiveStreamSessionResponse{
		LiveStreamSession: mapMediaLiveStreamSession(out),
	}, nil
}

func (h *MediaHandler) UpdateLiveStreamSessionStreamState(ctx context.Context, req *mediapb.UpdateLiveStreamSessionStreamStateRequest) (*mediapb.UpdateLiveStreamSessionStreamStateResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	current, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	requested, err := grpcshared.MapStreamTypeToDB(req.GetRequestedStreamType())
	if err != nil {
		return nil, grpcshared.InvalidArgument(err)
	}
	effective, err := grpcshared.MapStreamTypeToDB(req.GetEffectiveStreamType())
	if err != nil {
		return nil, grpcshared.InvalidArgument(err)
	}

	var switchedAt time.Time
	if req.GetSwitchedAt() != nil {
		if err := req.GetSwitchedAt().CheckValid(); err != nil {
			return nil, grpcshared.InvalidArgument(err)
		}
		switchedAt = req.GetSwitchedAt().AsTime()
	}

	out, err := h.ucUpdateLiveState.Execute(ctx, usecaselivestreamsession.UpdateStreamStateInput{
		SessionID:           req.GetSessionId(),
		RequestedStreamType: requested,
		EffectiveStreamType: effective,
		Reason:              req.GetReason(),
		SwitchedAt:          switchedAt,
	})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.UpdateLiveStreamSessionStreamStateResponse{
		LiveStreamSession: mapMediaLiveStreamSession(out),
	}, nil
}

func (h *MediaHandler) DeleteLiveStreamSession(ctx context.Context, req *mediapb.DeleteLiveStreamSessionRequest) (*mediapb.DeleteLiveStreamSessionResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	current, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out, err := h.ucDeleteLive.Execute(ctx, usecaselivestreamsession.DeleteInput{SessionID: req.GetSessionId()})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !out.Deleted {
		return nil, status.Error(codes.NotFound, "live stream session not found")
	}

	return &mediapb.DeleteLiveStreamSessionResponse{
		Deleted:           true,
		Message:           "ok",
		LiveStreamSession: mapMediaLiveStreamSession(out.Session),
	}, nil
}

// DeleteExpiredLiveStreamSession never deletes a session renewed after it was listed.
func (h *MediaHandler) ExpireLiveStreamSession(ctx context.Context, req *mediapb.ExpireLiveStreamSessionRequest) (*mediapb.ExpireLiveStreamSessionResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	current, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if errors.Is(err, portscommon.ErrNotFound) {
		return &mediapb.ExpireLiveStreamSessionResponse{}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	repo, ok := h.ucDeleteLive.Repo.(interface {
		Expire(context.Context, uint64) (portsmedia.DeleteLiveStreamSessionOutput, error)
	})
	if !ok {
		return nil, status.Error(codes.Unimplemented, "live session expiry unavailable")
	}
	out, err := repo.Expire(ctx, req.GetSessionId())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	response := &mediapb.ExpireLiveStreamSessionResponse{Expired: out.Deleted}
	if out.Deleted {
		response.LiveStreamSession = mapMediaLiveStreamSession(out.Session)
	}
	return response, nil
}

// DeleteExpiredLiveStreamSession never deletes a session renewed after it was listed.
func (h *MediaHandler) DeleteExpiredLiveStreamSession(ctx context.Context, req *mediapb.DeleteExpiredLiveStreamSessionRequest) (*mediapb.DeleteExpiredLiveStreamSessionResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	current, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if errors.Is(err, portscommon.ErrNotFound) {
		return &mediapb.DeleteExpiredLiveStreamSessionResponse{}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	repo, ok := h.ucDeleteLive.Repo.(interface {
		DeleteExpired(context.Context, uint64) (portsmedia.DeleteLiveStreamSessionOutput, error)
	})
	if !ok {
		return nil, status.Error(codes.Unimplemented, "conditional live session deletion unavailable")
	}
	out, err := repo.DeleteExpired(ctx, req.GetSessionId())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	response := &mediapb.DeleteExpiredLiveStreamSessionResponse{Deleted: out.Deleted}
	if out.Deleted {
		response.LiveStreamSession = mapMediaLiveStreamSession(out.Session)
	}
	return response, nil
}

// DeferExpiredLiveStreamSession advances the cleanup queue without extending a session.
func (h *MediaHandler) DeferExpiredLiveStreamSession(ctx context.Context, req *mediapb.DeferExpiredLiveStreamSessionRequest) (*mediapb.DeferExpiredLiveStreamSessionResponse, error) {
	if req == nil || req.GetSessionId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	current, err := h.ucGetLive.Execute(ctx, usecaselivestreamsession.GetInput{SessionID: req.GetSessionId()})
	if errors.Is(err, portscommon.ErrNotFound) {
		return &mediapb.DeferExpiredLiveStreamSessionResponse{}, nil
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live stream session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	repo, ok := h.ucDeleteLive.Repo.(interface {
		DeferExpired(context.Context, uint64) (bool, uint32, error)
	})
	if !ok {
		return nil, status.Error(codes.Unimplemented, "conditional live session deferral unavailable")
	}
	deferred, pruned, err := repo.DeferExpired(ctx, req.GetSessionId())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.DeferExpiredLiveStreamSessionResponse{Deferred: deferred, Pruned: pruned}, nil
}

// CheckLiveStreamSessionActive fails closed when the session cannot be verified.
func (h *MediaHandler) CheckLiveStreamSessionActive(ctx context.Context, req *mediapb.CheckLiveStreamSessionActiveRequest) (*mediapb.CheckLiveStreamSessionActiveResponse, error) {
	if req == nil || req.GetSessionId() == 0 || req.GetCameraId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "session_id and camera_id are required")
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}
	repo, ok := h.ucDeleteLive.Repo.(interface {
		IsActive(context.Context, uint64, uint64) (bool, error)
	})
	if !ok {
		return nil, status.Error(codes.Unimplemented, "session activity check unavailable")
	}
	active, err := repo.IsActive(ctx, req.GetSessionId(), req.GetCameraId())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.CheckLiveStreamSessionActiveResponse{Active: active}, nil
}

func (h *MediaHandler) CountActiveLiveStreamSessionsByCamera(ctx context.Context, req *mediapb.CountActiveLiveStreamSessionsByCameraRequest) (*mediapb.CountActiveLiveStreamSessionsByCameraResponse, error) {
	if req == nil || req.GetCameraId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "camera_id is required")
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}

	count, err := h.ucCountActiveLive.Execute(ctx, usecaselivestreamsession.CountActiveByCameraInput{
		CameraID: req.GetCameraId(),
	})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.CountActiveLiveStreamSessionsByCameraResponse{
		ActiveSessions: count,
	}, nil
}

func (h *MediaHandler) ListExpiredLiveStreamSessions(ctx context.Context, req *mediapb.ListExpiredLiveStreamSessionsRequest) (*mediapb.ListExpiredLiveStreamSessionsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, grpcshared.InvalidArgument(err)
	}
	items, err := h.ucListExpiredLive.Execute(ctx, usecaselivestreamsession.ListExpiredInput{
		CondominiumID: condominiumID,
		Limit:         req.GetLimit(),
	})
	if err != nil {
		if errors.Is(err, usecaselivestreamsession.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.LiveStreamSession, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaLiveStreamSession(item))
	}

	return &mediapb.ListExpiredLiveStreamSessionsResponse{Items: out}, nil
}
