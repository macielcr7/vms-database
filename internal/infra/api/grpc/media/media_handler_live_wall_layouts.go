package media

import (
	"context"
	"errors"

	usecaselivewalllayout "github.com/macielcr7/vms-database/internal/application/usecase/media/live_wall_layout"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ListLiveWallLayouts(ctx context.Context, req *mediapb.ListLiveWallLayoutsRequest) (*mediapb.ListLiveWallLayoutsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListLayouts.Execute(ctx, usecaselivewalllayout.ListInput{
		UserID: req.GetUserId(),
		RoleID: req.GetRoleId(),
	})
	if err != nil {
		if errors.Is(err, usecaselivewalllayout.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &mediapb.ListLiveWallLayoutsResponse{
		Items: make([]*mediapb.LiveWallLayout, 0, len(items)),
	}
	for _, item := range items {
		resp.Items = append(resp.Items, mapMediaLiveWallLayout(item))
	}
	return resp, nil
}

func (h *MediaHandler) CreateLiveWallLayout(ctx context.Context, req *mediapb.CreateLiveWallLayoutRequest) (*mediapb.CreateLiveWallLayoutResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucCreateLayout.Execute(ctx, usecaselivewalllayout.CreateInput{
		Name:           req.GetName(),
		OwnerUserID:    req.GetOwnerUserId(),
		DvrID:          req.GetDvrId(),
		GridPreset:     req.GetGridPreset(),
		CameraIDs:      req.GetCameraIds(),
		SharedWithRole: req.GetSharedWithRole(),
		SharedRoleID:   req.GetSharedRoleId(),
	})
	if err != nil {
		if errors.Is(err, usecaselivewalllayout.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "live wall layout already exists")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.CreateLiveWallLayoutResponse{
		Layout: mapMediaLiveWallLayout(item),
	}, nil
}

func (h *MediaHandler) UpdateLiveWallLayout(ctx context.Context, req *mediapb.UpdateLiveWallLayoutRequest) (*mediapb.UpdateLiveWallLayoutResponse, error) {
	if req == nil || req.GetLayoutId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "layout_id is required")
	}

	item, err := h.ucUpdateLayout.Execute(ctx, usecaselivewalllayout.UpdateInput{
		LayoutID:       req.GetLayoutId(),
		Name:           req.GetName(),
		OwnerUserID:    req.GetOwnerUserId(),
		DvrID:          req.GetDvrId(),
		GridPreset:     req.GetGridPreset(),
		CameraIDs:      req.GetCameraIds(),
		SharedWithRole: req.GetSharedWithRole(),
		SharedRoleID:   req.GetSharedRoleId(),
	})
	if err != nil {
		if errors.Is(err, usecaselivewalllayout.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "live wall layout not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "live wall layout already exists")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.UpdateLiveWallLayoutResponse{
		Layout: mapMediaLiveWallLayout(item),
	}, nil
}

func (h *MediaHandler) DeleteLiveWallLayout(ctx context.Context, req *mediapb.DeleteLiveWallLayoutRequest) (*mediapb.DeleteLiveWallLayoutResponse, error) {
	if req == nil || req.GetLayoutId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "layout_id is required")
	}

	deleted, err := h.ucDeleteLayout.Execute(ctx, usecaselivewalllayout.DeleteInput{
		LayoutID:    req.GetLayoutId(),
		OwnerUserID: req.GetOwnerUserId(),
	})
	if err != nil {
		if errors.Is(err, usecaselivewalllayout.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "live wall layout not found")
	}

	return &mediapb.DeleteLiveWallLayoutResponse{Deleted: true}, nil
}
