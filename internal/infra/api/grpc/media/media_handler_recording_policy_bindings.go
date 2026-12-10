package media

import (
	"context"
	"errors"

	usecasebinding "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_policy_binding"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ListRecordingPolicyBindings(ctx context.Context, req *mediapb.ListRecordingPolicyBindingsRequest) (*mediapb.ListRecordingPolicyBindingsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListPolicyBindings.Execute(ctx, usecasebinding.ListInput{
		ScopeKind: req.GetScopeKind(),
		ScopeIDs:  append([]uint64(nil), req.GetScopeIds()...),
	})
	if err != nil {
		if errors.Is(err, usecasebinding.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	out := make([]*mediapb.RecordingPolicyBinding, 0, len(items))
	for _, item := range items {
		out = append(out, mapMediaRecordingPolicyBinding(item))
	}
	return &mediapb.ListRecordingPolicyBindingsResponse{Items: out}, nil
}

func (h *MediaHandler) UpsertRecordingPolicyBinding(ctx context.Context, req *mediapb.UpsertRecordingPolicyBindingRequest) (*mediapb.UpsertRecordingPolicyBindingResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucUpsertPolicyBinding.Execute(ctx, usecasebinding.UpsertInput{
		ScopeKind:         req.GetScopeKind(),
		ScopeID:           req.GetScopeId(),
		RecordingPolicyID: req.GetRecordingPolicyId(),
		RetentionDays:     req.GetRetentionDays(),
		CreatedBy:         req.GetCreatedByUserId(),
		UpdatedBy:         req.GetUpdatedByUserId(),
	})
	if err != nil {
		if errors.Is(err, usecasebinding.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.UpsertRecordingPolicyBindingResponse{Binding: mapMediaRecordingPolicyBinding(item)}, nil
}

func (h *MediaHandler) DeleteRecordingPolicyBinding(ctx context.Context, req *mediapb.DeleteRecordingPolicyBindingRequest) (*mediapb.DeleteRecordingPolicyBindingResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	deleted, err := h.ucDeletePolicyBinding.Execute(ctx, usecasebinding.DeleteInput{
		ScopeKind: req.GetScopeKind(),
		ScopeID:   req.GetScopeId(),
	})
	if err != nil {
		if errors.Is(err, usecasebinding.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.DeleteRecordingPolicyBindingResponse{Deleted: deleted}, nil
}
