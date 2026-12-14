package media

import (
	"context"
	"errors"
	"strings"

	usecaseperiodrecording "github.com/macielcr7/vms-database/internal/application/usecase/media/period_recording"
	usecasereplay "github.com/macielcr7/vms-database/internal/application/usecase/media/replay"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) CreatePeriodRecording(ctx context.Context, req *mediapb.CreatePeriodRecordingRequest) (*mediapb.CreatePeriodRecordingResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if err := h.ensureDvrInScope(ctx, req.GetContext(), req.GetDvrId()); err != nil {
		return nil, err
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}

	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, grpcshared.InvalidArgument(err)
	}
	item, err := h.ucCreatePeriod.Execute(ctx, usecaseperiodrecording.CreateInput{
		CondominiumID: condominiumID,
		DvrID:         req.GetDvrId(),
		CameraID:      req.GetCameraId(),
		UserID:        req.GetUserId(),
		StartTime:     grpcshared.FromTimestamp(req.GetStartTime()),
		EndTime:       grpcshared.FromTimestamp(req.GetEndTime()),
		ReleaseAt:     grpcshared.FromTimestamp(req.GetReleaseAt()),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "camera changed or period reserved")
		}
		if errors.Is(err, usecaseperiodrecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.CreatePeriodRecordingResponse{PeriodRecording: mapMediaPeriodRecording(item)}, nil
}

// A distinct method fails closed against a database that predates the reservation guard.
func (h *MediaHandler) CreateTimelineRecovery(ctx context.Context, req *mediapb.CreateTimelineRecoveryRequest) (*mediapb.CreateTimelineRecoveryResponse, error) {
	if req == nil || !req.GetStartTime().IsValid() || !req.GetEndTime().IsValid() {
		return nil, status.Error(codes.InvalidArgument, "invalid recovery timestamps")
	}
	if err := h.ensureDvrInScope(ctx, req.GetContext(), req.GetDvrId()); err != nil {
		return nil, err
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}
	scope, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, grpcshared.InvalidArgument(err)
	}
	item, err := h.ucCreatePeriod.Execute(ctx, usecaseperiodrecording.CreateInput{
		Assisted: true, CondominiumID: scope, DvrID: req.GetDvrId(), CameraID: req.GetCameraId(), UserID: req.GetUserId(),
		StartTime: req.GetStartTime().AsTime(), EndTime: req.GetEndTime().AsTime(),
	})
	switch {
	case errors.Is(err, portscommon.ErrConflict):
		return nil, status.Error(codes.FailedPrecondition, "period no longer available for recovery")
	case errors.Is(err, usecaseperiodrecording.ErrInvalidInput):
		return nil, grpcshared.InvalidArgument(err)
	case err != nil:
		return nil, status.Error(codes.Internal, "recovery reservation failed")
	}
	return &mediapb.CreateTimelineRecoveryResponse{PeriodRecording: mapMediaPeriodRecording(item)}, nil
}

func (h *MediaHandler) ListPeriodRecordings(ctx context.Context, req *mediapb.ListPeriodRecordingsRequest) (*mediapb.ListPeriodRecordingsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusFilter, err := mapPeriodRecordingStatusToDB(req.GetStatus())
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
	out, err := h.ucListPeriod.Execute(ctx, usecaseperiodrecording.ListInput{
		Filter: portsmedia.PeriodRecordingListFilter{
			Window:        window,
			DvrID:         req.GetDvrId(),
			CameraID:      req.GetCameraId(),
			UserID:        req.GetUserId(),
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
		if errors.Is(err, usecaseperiodrecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	items := make([]*mediapb.PeriodRecording, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, mapMediaPeriodRecording(item))
	}

	page := req.GetPage()
	if page == 0 {
		page = 1
	}
	perPage := req.GetPerPage()
	if perPage == 0 {
		perPage = 20
	}

	return &mediapb.ListPeriodRecordingsResponse{
		TimeWindowApplied: window != nil,
		Items:             items,
		Page:              page,
		PerPage:           perPage,
		Total:             out.Total,
	}, nil
}

func (h *MediaHandler) GetPeriodRecording(ctx context.Context, req *mediapb.GetPeriodRecordingRequest) (*mediapb.GetPeriodRecordingResponse, error) {
	if req == nil || req.PeriodRecordingId == 0 {
		return nil, status.Error(codes.InvalidArgument, "period_recording_id is required")
	}

	item, err := h.ucGetPeriod.Execute(ctx, usecaseperiodrecording.GetInput{PeriodRecordingID: req.GetPeriodRecordingId()})
	if err != nil {
		if errors.Is(err, usecaseperiodrecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "period recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), item.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "period recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.GetPeriodRecordingResponse{PeriodRecording: mapMediaPeriodRecording(item)}, nil
}

func (h *MediaHandler) UpdatePeriodRecordingStatus(ctx context.Context, req *mediapb.UpdatePeriodRecordingStatusRequest) (*mediapb.UpdatePeriodRecordingStatusResponse, error) {
	if req == nil || req.PeriodRecordingId == 0 {
		return nil, status.Error(codes.InvalidArgument, "period_recording_id is required")
	}
	current, err := h.ucGetPeriod.Execute(ctx, usecaseperiodrecording.GetInput{PeriodRecordingID: req.GetPeriodRecordingId()})
	if err != nil {
		if errors.Is(err, usecaseperiodrecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "period recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "period recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	var patch portsmedia.PeriodRecordingUpdateStatusPatch
	if req.Status != nil {
		s, err := mapPeriodRecordingStatusToDB(req.GetStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if s != "" {
			patch.Status = &s
		}
	}
	if req.StatusMessage != nil {
		v := req.GetStatusMessage()
		patch.StatusMessage = &v
	}
	if req.ReplaySessionId != nil {
		v := req.GetReplaySessionId()
		replay, err := h.ucGetReplay.Execute(ctx, usecasereplay.GetInput{ReplaySessionID: v})
		if err != nil {
			if errors.Is(err, usecasereplay.ErrInvalidInput) {
				return nil, grpcshared.InvalidArgument(err)
			}
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "replay session not found")
			}
			return nil, status.Error(codes.Internal, err.Error())
		}
		if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), replay.CondominiumID); err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "replay session not found")
			}
			return nil, status.Error(codes.Internal, err.Error())
		}
		patch.ReplaySessionID = &v
	}

	updated, err := h.ucUpdatePeriod.Execute(ctx, usecaseperiodrecording.UpdateStatusInput{
		PeriodRecordingID: req.GetPeriodRecordingId(),
		Patch:             patch,
	})
	if err != nil {
		if errors.Is(err, usecaseperiodrecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "period recording not found")
	}
	return &mediapb.UpdatePeriodRecordingStatusResponse{Updated: true, Message: "ok"}, nil
}
