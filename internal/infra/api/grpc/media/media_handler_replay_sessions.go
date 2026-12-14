package media

import (
	"context"
	"errors"
	"strings"

	usecasereplay "github.com/macielcr7/vms-database/internal/application/usecase/media/replay"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) CreateReplaySession(ctx context.Context, req *mediapb.CreateReplaySessionRequest) (*mediapb.CreateReplaySessionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if err := h.ensureDvrInScope(ctx, req.GetContext(), req.GetDvrId()); err != nil {
		return nil, err
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}

	session, err := h.ucCreateReplay.Execute(ctx, usecasereplay.CreateInput{
		DvrID:     req.DvrId,
		CameraID:  req.CameraId,
		UserID:    req.UserId,
		StartTime: grpcshared.FromTimestamp(req.StartTime),
		EndTime:   grpcshared.FromTimestamp(req.EndTime),
		FileName:  req.FileName,
		FilePath:  req.FilePath,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "camera changed or period reserved")
		}
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.CreateReplaySessionResponse{ReplaySession: mapMediaReplaySession(session)}, nil
}

func (h *MediaHandler) ListReplaySessions(ctx context.Context, req *mediapb.ListReplaySessionsRequest) (*mediapb.ListReplaySessionsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusFilter, err := mapReplayStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	window, err := mediaTimeWindow(req.GetFrom(), req.GetTo())
	if err != nil {
		return nil, err
	}
	out, err := h.ucListReplay.Execute(ctx, usecasereplay.ListInput{
		Filter: portsmedia.ReplaySessionListFilter{
			Window:        window,
			DvrID:         req.GetDvrId(),
			CameraID:      req.GetCameraId(),
			CondominiumID: condominiumID,
			Status:        strings.TrimSpace(statusFilter),
			Query:         strings.TrimSpace(req.GetQuery()),
		},
		Pagination: portscommon.Pagination{
			Page:    int(req.GetPage()),
			PerPage: int(req.GetPerPage()),
			Sort:    strings.TrimSpace(req.GetSort()),
			Order:   strings.TrimSpace(req.GetOrder()),
			Query:   strings.TrimSpace(req.GetQuery()),
		},
	})
	if err != nil {
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	items := make([]*mediapb.ReplaySession, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, mapMediaReplaySession(item))
	}

	return &mediapb.ListReplaySessionsResponse{
		Items:             items,
		TimeWindowApplied: window != nil,
		Page:              uint32(portscommon.NormalizePage(int(req.GetPage()))),
		PerPage:           uint32(portscommon.NormalizePerPage(int(req.GetPerPage()))),
		Total:             out.Total,
	}, nil
}

func (h *MediaHandler) GetReplaySession(ctx context.Context, req *mediapb.GetReplaySessionRequest) (*mediapb.GetReplaySessionResponse, error) {
	if req == nil || req.ReplaySessionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "replay_session_id is required")
	}

	session, err := h.ucGetReplay.Execute(ctx, usecasereplay.GetInput{ReplaySessionID: req.ReplaySessionId})
	if err != nil {
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "replay session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), session.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "replay session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.GetReplaySessionResponse{ReplaySession: mapMediaReplaySession(session)}, nil
}

func (h *MediaHandler) ReserveReplayRecovery(ctx context.Context, req *mediapb.ReserveReplayRecoveryRequest) (*mediapb.ReserveReplayRecoveryResponse, error) {
	if _, err := h.GetReplaySession(ctx, &mediapb.GetReplaySessionRequest{Context: req.GetContext(), ReplaySessionId: req.GetReplaySessionId()}); err != nil {
		return nil, err
	}
	session, reserved, err := h.ucGetReplay.Repo.ReserveRecovery(ctx, req.GetReplaySessionId(), req.GetExpectedCaptureGeneration())
	if errors.Is(err, portscommon.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "replay session not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.ReserveReplayRecoveryResponse{ReplaySession: mapMediaReplaySession(session), Reserved: reserved}, nil
}

func (h *MediaHandler) UpdateReplayCapture(ctx context.Context, req *mediapb.UpdateReplayCaptureRequest) (*mediapb.UpdateReplayCaptureResponse, error) {
	next, err := mapReplayStatusToDB(req.GetStatus())
	if err != nil || (next != "downloading" && next != "completed" && next != "failed") {
		return nil, status.Error(codes.InvalidArgument, "invalid replay capture status")
	}
	frameRate := strings.TrimSpace(req.GetSourceFrameRate())
	if len(frameRate) > 64 {
		return nil, status.Error(codes.InvalidArgument, "invalid source_frame_rate")
	}
	if _, err := h.GetReplaySession(ctx, &mediapb.GetReplaySessionRequest{Context: req.GetContext(), ReplaySessionId: req.GetReplaySessionId()}); err != nil {
		return nil, err
	}
	result, err := h.ucGetReplay.Repo.UpdateCapture(ctx, req.GetReplaySessionId(), portsmedia.ReplayCaptureUpdate{
		Generation: req.GetCaptureGeneration(), Status: next, SourceFrameRate: frameRate, Error: strings.TrimSpace(req.GetError()),
	})
	if errors.Is(err, portscommon.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "replay session not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.UpdateReplayCaptureResponse{Accepted: result.Accepted, Changed: result.Changed}, nil
}

func (h *MediaHandler) UpdateReplaySession(ctx context.Context, req *mediapb.UpdateReplaySessionRequest) (*mediapb.UpdateReplaySessionResponse, error) {
	if req == nil || req.ReplaySessionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "replay_session_id is required")
	}

	current, err := h.ucGetReplay.Execute(ctx, usecasereplay.GetInput{ReplaySessionID: req.ReplaySessionId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "replay session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "replay session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	var patch portsmedia.ReplaySessionUpdatePatch
	patch.SourceFrameRate = req.SourceFrameRate
	if req.FileSize != nil {
		v := req.GetFileSize()
		patch.FileSize = &v
	}
	if req.Status != nil {
		s, err := mapReplayStatusToDB(req.GetStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if s != "" {
			patch.Status = &s
		}
	}
	if req.ConversionStatus != nil {
		s, err := mapConversionStatusToDB(req.GetConversionStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if s != "" {
			patch.ConversionStatus = &s
		}
	}
	if req.ExpectedConversionStatus != nil {
		s, err := mapConversionStatusToDB(req.GetExpectedConversionStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if s != "" {
			patch.ExpectedConversionStatus = &s
		}
	}
	patch.ExpectedConversionGeneration = req.ExpectedConversionGeneration
	if req.Mp4FileName != nil {
		v := req.GetMp4FileName()
		patch.Mp4FileName = &v
	}
	if req.Mp4FilePath != nil {
		v := req.GetMp4FilePath()
		patch.Mp4FilePath = &v
	}
	if req.Mp4FileSize != nil {
		v := req.GetMp4FileSize()
		patch.Mp4FileSize = &v
	}
	if req.Mp4DurationSeconds != nil {
		v := req.GetMp4DurationSeconds()
		patch.Mp4DurationSeconds = &v
	}
	if req.ConversionStartedAt != nil {
		v := grpcshared.FromTimestamp(req.GetConversionStartedAt())
		patch.ConversionStartedAt = &v
	}
	if req.ExpectedConversionStartedAt != nil {
		v := grpcshared.FromTimestamp(req.GetExpectedConversionStartedAt())
		patch.ExpectedConversionStartedAt = &v
	}
	if req.ConversionCompletedAt != nil {
		v := grpcshared.FromTimestamp(req.GetConversionCompletedAt())
		patch.ConversionCompletedAt = &v
	}
	if req.ConversionError != nil {
		v := req.GetConversionError()
		patch.ConversionError = &v
	}
	if req.OriginalDeleted != nil {
		v := req.GetOriginalDeleted()
		patch.OriginalDeleted = &v
	}

	updated, err := h.ucUpdateReplay.Execute(ctx, usecasereplay.UpdateInput{ReplaySessionID: req.ReplaySessionId, Patch: patch})
	if err != nil {
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "replay session update precondition failed")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "replay session not found")
	}
	h.recoverConversionAlert(ctx, "replay", req.ReplaySessionId, patch.OriginalDeleted, patch.ExpectedConversionStatus, patch.ExpectedConversionGeneration)
	return &mediapb.UpdateReplaySessionResponse{Updated: true, Message: "ok"}, nil
}

func (h *MediaHandler) DeleteReplaySession(ctx context.Context, req *mediapb.DeleteReplaySessionRequest) (*mediapb.DeleteReplaySessionResponse, error) {
	if req == nil || req.ReplaySessionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "replay_session_id is required")
	}
	current, err := h.ucGetReplay.Execute(ctx, usecasereplay.GetInput{ReplaySessionID: req.ReplaySessionId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "replay session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "replay session not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	deleted, err := h.ucDeleteReplay.Execute(ctx, usecasereplay.DeleteInput{ReplaySessionID: req.ReplaySessionId})
	if err != nil {
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "replay session not found")
	}
	return &mediapb.DeleteReplaySessionResponse{Deleted: true, Message: "ok"}, nil
}

func (h *MediaHandler) ListPendingConversionReplaySessions(ctx context.Context, req *mediapb.ListPendingConversionReplaySessionsRequest) (*mediapb.ListPendingConversionReplaySessionsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListPendingRep.Execute(ctx, usecasereplay.ListPendingConversionInput{
		ConversionStatuses: mapConversionStatusesToDB(req.GetConversionStatuses()),
		Limit:              req.GetLimit(),
	})
	if err != nil {
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.ReplaySession, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaReplaySession(item))
	}
	return &mediapb.ListPendingConversionReplaySessionsResponse{Items: out}, nil
}

func (h *MediaHandler) ListExpiredReplaySessions(ctx context.Context, req *mediapb.ListExpiredReplaySessionsRequest) (*mediapb.ListExpiredReplaySessionsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListExpiredRep.Execute(ctx, usecasereplay.ListExpiredInput{
		CreatedBefore:      grpcshared.FromTimestamp(req.GetCreatedBefore()),
		Statuses:           mapReplayStatusesToDB(req.GetStatuses()),
		ConversionStatuses: mapConversionStatusesToDB(req.GetConversionStatuses()),
		Limit:              req.GetLimit(),
	})
	if err != nil {
		if errors.Is(err, usecasereplay.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.ReplaySession, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaReplaySession(item))
	}
	return &mediapb.ListExpiredReplaySessionsResponse{Items: out}, nil
}
