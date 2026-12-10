package media

import (
	"context"
	"errors"

	usecaserecordingpolicy "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_policy"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ListRecordingPolicies(ctx context.Context, req *mediapb.ListRecordingPoliciesRequest) (*mediapb.ListRecordingPoliciesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListPolicies.Execute(ctx)
	if err != nil {
		if errors.Is(err, usecaserecordingpolicy.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.RecordingPolicy, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaRecordingPolicy(item))
	}
	return &mediapb.ListRecordingPoliciesResponse{Items: out}, nil
}

func (h *MediaHandler) ReplaceRecordingPolicies(ctx context.Context, req *mediapb.ReplaceRecordingPoliciesRequest) (*mediapb.ReplaceRecordingPoliciesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items := make([]domainmedia.RecordingPolicyParams, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		if item == nil {
			continue
		}
		items = append(items, domainmedia.RecordingPolicyParams{
			ID:            item.GetId(),
			Name:          item.GetName(),
			Description:   item.GetDescription(),
			Enabled:       item.GetEnabled(),
			Status:        item.GetStatus(),
			RetentionDays: item.GetRetentionDays(),
			StartTime:     item.GetStartTime(),
			EndTime:       item.GetEndTime(),
			DaysOfWeek:    append([]uint32(nil), item.GetDaysOfWeek()...),
			CreatedBy:     item.GetCreatedByUserId(),
			UpdatedBy:     item.GetUpdatedByUserId(),
			CreatedAt:     grpcshared.FromTimestamp(item.GetCreatedAt()),
			UpdatedAt:     grpcshared.FromTimestamp(item.GetUpdatedAt()),
		})
	}

	out, err := h.ucReplacePolicies.Execute(ctx, usecaserecordingpolicy.ReplaceInput{Items: items})
	if err != nil {
		if errors.Is(err, usecaserecordingpolicy.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	respItems := make([]*mediapb.RecordingPolicy, 0, len(out))
	for _, item := range out {
		respItems = append(respItems, mapMediaRecordingPolicy(item))
	}
	return &mediapb.ReplaceRecordingPoliciesResponse{Items: respItems}, nil
}
