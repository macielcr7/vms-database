package media

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	usecaserecording "github.com/macielcr7/vms-database/internal/application/usecase/media/recording"
	usecaserecordingschedule "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_schedule"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) CreateRecording(ctx context.Context, req *mediapb.CreateRecordingRequest) (*mediapb.CreateRecordingResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	recType, err := mapRecordingTypeToDB(req.RecordingType)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := h.ensureDvrInScope(ctx, req.GetContext(), req.GetDvrId()); err != nil {
		return nil, err
	}
	if err := h.ensureCameraInScope(ctx, req.GetContext(), req.GetCameraId()); err != nil {
		return nil, err
	}

	rec, err := h.ucCreateRecording.Execute(ctx, usecaserecording.CreateInput{
		DvrID:           req.DvrId,
		CameraID:        req.CameraId,
		UserID:          req.UserId,
		ScheduleID:      req.GetScheduleId(),
		RetentionDays:   req.GetRetentionDays(),
		RecordingType:   recType,
		StartTime:       grpcshared.FromTimestamp(req.StartTime),
		EndTime:         grpcshared.FromTimestamp(req.EndTime),
		DurationSeconds: req.DurationSeconds,
		FileName:        req.FileName,
		FilePath:        req.FilePath,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "camera changed or period reserved")
		}
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.CreateRecordingResponse{Recording: mapMediaRecording(rec)}, nil
}

func (h *MediaHandler) ListRecordings(ctx context.Context, req *mediapb.ListRecordingsRequest) (*mediapb.ListRecordingsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := mapRecordingStatusToDB(req.GetStatus())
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
	out, err := h.ucListRecording.Execute(ctx, usecaserecording.ListInput{
		Filter: portsmedia.RecordingListFilter{
			Window:        window,
			DvrID:         req.GetDvrId(),
			CameraID:      req.GetCameraId(),
			CondominiumID: condominiumID,
			Status:        statusStr,
			Query:         req.GetQuery(),
		},
		Pagination: portscommon.Pagination{
			Page:    int(req.GetPage()),
			PerPage: int(req.GetPerPage()),
			Sort:    req.GetSort(),
			Order:   req.GetOrder(),
			Query:   req.GetQuery(),
		},
	})
	if err != nil {
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &mediapb.ListRecordingsResponse{
		TimeWindowApplied: window != nil,
		Page:              uint32(portscommon.NormalizePage(int(req.GetPage()))),
		PerPage:           uint32(portscommon.NormalizePerPage(int(req.GetPerPage()))),
		Total:             out.Total,
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, mapMediaRecording(item))
	}
	return resp, nil
}

func (h *MediaHandler) GetRecording(ctx context.Context, req *mediapb.GetRecordingRequest) (*mediapb.GetRecordingResponse, error) {
	if req == nil || req.RecordingId == 0 {
		return nil, status.Error(codes.InvalidArgument, "recording_id is required")
	}

	rec, err := h.ucGetRecording.Execute(ctx, usecaserecording.GetInput{RecordingID: req.RecordingId})
	if err != nil {
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), rec.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.GetRecordingResponse{Recording: mapMediaRecording(rec)}, nil
}

func (h *MediaHandler) ReserveRecordingContinuation(ctx context.Context, req *mediapb.ReserveRecordingContinuationRequest) (*mediapb.ReserveRecordingContinuationResponse, error) {
	if _, err := h.GetRecording(ctx, &mediapb.GetRecordingRequest{Context: req.GetContext(), RecordingId: req.GetRecordingId()}); err != nil {
		return nil, err
	}
	reservation, err := h.ucGetRecording.Repo.ReserveContinuation(ctx, req.GetRecordingId(), req.GetMinSeconds())
	if errors.Is(err, portscommon.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "recording not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	resp := &mediapb.ReserveRecordingContinuationResponse{
		Claimed:          reservation.Claimed,
		RemainingSeconds: reservation.RemainingSeconds,
		Message:          reservation.Message,
	}
	if reservation.Recording.ID != 0 {
		resp.Recording = mapMediaRecording(reservation.Recording)
	}
	return resp, nil
}

func (h *MediaHandler) UpdateRecordingContinuation(ctx context.Context, req *mediapb.UpdateRecordingContinuationRequest) (*mediapb.UpdateRecordingContinuationResponse, error) {
	next, err := mapRecordingStatusToDB(req.GetStatus())
	if err != nil || (next != "processing" && next != "completed" && next != "failed") {
		return nil, status.Error(codes.InvalidArgument, "invalid recording continuation status")
	}
	token := req.GetStartToken()
	if _, err := hex.DecodeString(token); err != nil || len(token) != 32 || req.GetContinuationGeneration() == 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid recording continuation identity")
	}
	if req.CapturedDurationMs != nil && (next != "completed" || !domainmedia.CapturedDurationValid(req.CapturedDurationMs)) {
		return nil, status.Error(codes.InvalidArgument, "invalid captured_duration_ms")
	}
	frameRate := strings.TrimSpace(req.GetSourceFrameRate())
	if len(frameRate) > 64 {
		return nil, status.Error(codes.InvalidArgument, "invalid source_frame_rate")
	}
	if _, err := h.GetRecording(ctx, &mediapb.GetRecordingRequest{Context: req.GetContext(), RecordingId: req.GetRecordingId()}); err != nil {
		return nil, err
	}
	result, err := h.ucGetRecording.Repo.UpdateContinuation(ctx, req.GetRecordingId(), portsmedia.RecordingContinuationUpdate{
		Generation: req.GetContinuationGeneration(), StartToken: token, Status: next,
		Message: strings.TrimSpace(req.GetStatusMessage()), SourceFrameRate: frameRate, CapturedDurationMS: req.CapturedDurationMs,
	})
	if errors.Is(err, portscommon.ErrNotFound) {
		return nil, status.Error(codes.NotFound, "recording not found")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.UpdateRecordingContinuationResponse{Accepted: result.Accepted, Changed: result.Changed}, nil
}

func (h *MediaHandler) UpdateRecording(ctx context.Context, req *mediapb.UpdateRecordingRequest) (*mediapb.UpdateRecordingResponse, error) {
	if req == nil || req.RecordingId == 0 {
		return nil, status.Error(codes.InvalidArgument, "recording_id is required")
	}

	current, err := h.ucGetRecording.Execute(ctx, usecaserecording.GetInput{RecordingID: req.RecordingId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	var patch portsmedia.RecordingUpdatePatch
	patch.SourceFrameRate = req.SourceFrameRate
	patch.CapturedDurationMS = req.CapturedDurationMs
	if req.FileSize != nil {
		v := req.GetFileSize()
		patch.FileSize = &v
	}
	if req.DurationSeconds != nil {
		v := req.GetDurationSeconds()
		patch.DurationSeconds = &v
	}
	if req.Status != nil {
		s, err := mapRecordingStatusToDB(req.GetStatus())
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
	if req.ReplacementRecordingId != nil {
		v := req.GetReplacementRecordingId()
		patch.ReplacementRecordingID = &v
	}
	if req.RootRecordingId != nil {
		v := req.GetRootRecordingId()
		patch.RootRecordingID = &v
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

	updated, err := h.ucUpdateRecording.Execute(ctx, usecaserecording.UpdateInput{RecordingID: req.RecordingId, Patch: patch})
	if err != nil {
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "recording update precondition failed")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "recording not found")
	}
	h.recoverConversionAlert(ctx, "recording", req.RecordingId, patch.OriginalDeleted, patch.ExpectedConversionStatus, patch.ExpectedConversionGeneration)
	return &mediapb.UpdateRecordingResponse{Updated: true, Message: "ok"}, nil
}

func (h *MediaHandler) DeleteRecording(ctx context.Context, req *mediapb.DeleteRecordingRequest) (*mediapb.DeleteRecordingResponse, error) {
	if req == nil || req.RecordingId == 0 {
		return nil, status.Error(codes.InvalidArgument, "recording_id is required")
	}
	current, err := h.ucGetRecording.Execute(ctx, usecaserecording.GetInput{RecordingID: req.RecordingId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	deleted, err := h.ucDeleteRecording.Execute(ctx, usecaserecording.DeleteInput{RecordingID: req.RecordingId})
	if err != nil {
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "recording not found")
	}
	return &mediapb.DeleteRecordingResponse{Deleted: true, Message: "ok"}, nil
}

func (h *MediaHandler) ListDueRecordingSchedules(ctx context.Context, req *mediapb.ListDueRecordingSchedulesRequest) (*mediapb.ListDueRecordingSchedulesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListDueSched.Execute(ctx, usecaserecordingschedule.ListDueInput{
		Now:   grpcshared.FromTimestamp(req.GetNow()),
		Limit: req.GetLimit(),
	})
	if err != nil {
		if errors.Is(err, usecaserecordingschedule.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.RecordingSchedule, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaRecordingSchedule(item))
	}
	return &mediapb.ListDueRecordingSchedulesResponse{Items: out}, nil
}

func (h *MediaHandler) UpdateRecordingScheduleRun(ctx context.Context, req *mediapb.UpdateRecordingScheduleRunRequest) (*mediapb.UpdateRecordingScheduleRunResponse, error) {
	if req == nil || req.ScheduleId == 0 {
		return nil, status.Error(codes.InvalidArgument, "schedule_id is required")
	}

	var lastRunTime *time.Time
	if req.LastRunTime != nil {
		value := grpcshared.FromTimestamp(req.GetLastRunTime())
		lastRunTime = &value
	}

	updated, err := h.ucUpdateSchedRun.Execute(ctx, usecaserecordingschedule.UpdateRunInput{
		ScheduleID:  req.ScheduleId,
		LastRunTime: lastRunTime,
		NextRunTime: grpcshared.FromTimestamp(req.GetNextRunTime()),
	})
	if err != nil {
		if errors.Is(err, usecaserecordingschedule.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "recording schedule not found")
	}
	return &mediapb.UpdateRecordingScheduleRunResponse{Updated: true, Message: "ok"}, nil
}

func (h *MediaHandler) ListPendingConversionRecordings(ctx context.Context, req *mediapb.ListPendingConversionRecordingsRequest) (*mediapb.ListPendingConversionRecordingsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListPendingRec.Execute(ctx, usecaserecording.ListPendingConversionInput{
		ConversionStatuses: mapConversionStatusesToDB(req.GetConversionStatuses()),
		Limit:              req.GetLimit(),
	})
	if err != nil {
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.Recording, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaRecording(item))
	}
	return &mediapb.ListPendingConversionRecordingsResponse{Items: out}, nil
}

func (h *MediaHandler) ListExpiredRecordings(ctx context.Context, req *mediapb.ListExpiredRecordingsRequest) (*mediapb.ListExpiredRecordingsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListExpiredRec.Execute(ctx, usecaserecording.ListExpiredInput{
		ReferenceTime:        grpcshared.FromTimestamp(req.GetReferenceTime()),
		DefaultRetentionDays: req.GetDefaultRetentionDays(),
		Statuses:             mapRecordingStatusesToDB(req.GetStatuses()),
		ConversionStatuses:   mapConversionStatusesToDB(req.GetConversionStatuses()),
		Limit:                req.GetLimit(),
	})
	if err != nil {
		if errors.Is(err, usecaserecording.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.Recording, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaRecording(item))
	}
	return &mediapb.ListExpiredRecordingsResponse{Items: out}, nil
}
