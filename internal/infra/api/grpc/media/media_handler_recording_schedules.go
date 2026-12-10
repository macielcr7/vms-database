package media

import (
	"context"
	"errors"
	"strings"

	usecaserecordingschedule "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_schedule"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ListRecordingSchedules(ctx context.Context, req *mediapb.ListRecordingSchedulesRequest) (*mediapb.ListRecordingSchedulesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	var enabled *bool
	if req.Enabled != nil {
		value := req.GetEnabled()
		enabled = &value
	}

	out, err := h.ucListSchedules.Execute(ctx, usecaserecordingschedule.ListInput{
		Filter: portsmedia.RecordingScheduleListFilter{
			ScheduleID: req.GetScheduleId(),
			DvrID:      req.GetDvrId(),
			CameraID:   req.GetCameraId(),
			Status:     strings.ToLower(strings.TrimSpace(req.GetStatus())),
			Enabled:    enabled,
			Query:      strings.TrimSpace(req.GetQuery()),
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
		if errors.Is(err, usecaserecordingschedule.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	items := make([]*mediapb.RecordingSchedule, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, mapMediaRecordingSchedule(item))
	}

	page := req.GetPage()
	if page == 0 {
		page = 1
	}
	perPage := req.GetPerPage()
	if perPage == 0 {
		perPage = 20
	}

	return &mediapb.ListRecordingSchedulesResponse{
		Items:   items,
		Page:    page,
		PerPage: perPage,
		Total:   out.Total,
	}, nil
}

func (h *MediaHandler) CreateRecordingSchedule(ctx context.Context, req *mediapb.CreateRecordingScheduleRequest) (*mediapb.CreateRecordingScheduleResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucCreateSchedule.Execute(ctx, usecaserecordingschedule.CreateInput{
		DvrID:        req.GetDvrId(),
		CameraID:     req.GetCameraId(),
		UserID:       req.GetUserId(),
		ScheduleName: req.GetScheduleName(),
		Enabled:      req.GetEnabled(),
		StartTime:    req.GetStartTime(),
		EndTime:      req.GetEndTime(),
		DaysOfWeek:   append([]uint32(nil), req.GetDaysOfWeek()...),
		Status:       req.GetStatus(),
	})
	if err != nil {
		if errors.Is(err, usecaserecordingschedule.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.CreateRecordingScheduleResponse{RecordingSchedule: mapMediaRecordingSchedule(item)}, nil
}

func (h *MediaHandler) UpdateRecordingSchedule(ctx context.Context, req *mediapb.UpdateRecordingScheduleRequest) (*mediapb.UpdateRecordingScheduleResponse, error) {
	if req == nil || req.GetScheduleId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "schedule_id is required")
	}

	item, err := h.ucUpdateSchedule.Execute(ctx, usecaserecordingschedule.UpdateInput{
		ScheduleID:   req.GetScheduleId(),
		DvrID:        req.GetDvrId(),
		CameraID:     req.GetCameraId(),
		UserID:       req.GetUserId(),
		ScheduleName: req.GetScheduleName(),
		Enabled:      req.GetEnabled(),
		StartTime:    req.GetStartTime(),
		EndTime:      req.GetEndTime(),
		DaysOfWeek:   append([]uint32(nil), req.GetDaysOfWeek()...),
		Status:       req.GetStatus(),
	})
	if err != nil {
		if errors.Is(err, usecaserecordingschedule.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "recording schedule not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.UpdateRecordingScheduleResponse{RecordingSchedule: mapMediaRecordingSchedule(item)}, nil
}

func (h *MediaHandler) DeleteRecordingSchedule(ctx context.Context, req *mediapb.DeleteRecordingScheduleRequest) (*mediapb.DeleteRecordingScheduleResponse, error) {
	if req == nil || req.GetScheduleId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "schedule_id is required")
	}

	deleted, err := h.ucDeleteSchedule.Execute(ctx, usecaserecordingschedule.DeleteInput{ScheduleID: req.GetScheduleId()})
	if err != nil {
		if errors.Is(err, usecaserecordingschedule.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.DeleteRecordingScheduleResponse{Deleted: deleted}, nil
}
