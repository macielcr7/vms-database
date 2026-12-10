package media

import (
	"context"
	"errors"

	usecasecameragroup "github.com/macielcr7/vms-database/internal/application/usecase/media/camera_group"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ListCameraGroups(ctx context.Context, req *mediapb.ListCameraGroupsRequest) (*mediapb.ListCameraGroupsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListGroups.Execute(ctx, usecasecameragroup.ListInput{
		UserID: req.GetUserId(),
		RoleID: req.GetRoleId(),
	})
	if err != nil {
		if errors.Is(err, usecasecameragroup.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &mediapb.ListCameraGroupsResponse{
		Items: make([]*mediapb.CameraGroup, 0, len(items)),
	}
	for _, item := range items {
		resp.Items = append(resp.Items, mapMediaCameraGroup(item))
	}
	return resp, nil
}

func (h *MediaHandler) CreateCameraGroup(ctx context.Context, req *mediapb.CreateCameraGroupRequest) (*mediapb.CreateCameraGroupResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucCreateGroup.Execute(ctx, usecasecameragroup.CreateInput{
		Name:           req.GetName(),
		OwnerUserID:    req.GetOwnerUserId(),
		DvrID:          req.GetDvrId(),
		CameraIDs:      req.GetCameraIds(),
		SharedWithRole: req.GetSharedWithRole(),
		SharedRoleID:   req.GetSharedRoleId(),
	})
	if err != nil {
		if errors.Is(err, usecasecameragroup.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "camera group already exists")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.CreateCameraGroupResponse{
		Group: mapMediaCameraGroup(item),
	}, nil
}

func (h *MediaHandler) UpdateCameraGroup(ctx context.Context, req *mediapb.UpdateCameraGroupRequest) (*mediapb.UpdateCameraGroupResponse, error) {
	if req == nil || req.GetGroupId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "group_id is required")
	}

	item, err := h.ucUpdateGroup.Execute(ctx, usecasecameragroup.UpdateInput{
		GroupID:        req.GetGroupId(),
		Name:           req.GetName(),
		OwnerUserID:    req.GetOwnerUserId(),
		DvrID:          req.GetDvrId(),
		CameraIDs:      req.GetCameraIds(),
		SharedWithRole: req.GetSharedWithRole(),
		SharedRoleID:   req.GetSharedRoleId(),
	})
	if err != nil {
		if errors.Is(err, usecasecameragroup.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera group not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "camera group already exists")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.UpdateCameraGroupResponse{
		Group: mapMediaCameraGroup(item),
	}, nil
}

func (h *MediaHandler) DeleteCameraGroup(ctx context.Context, req *mediapb.DeleteCameraGroupRequest) (*mediapb.DeleteCameraGroupResponse, error) {
	if req == nil || req.GetGroupId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "group_id is required")
	}

	deleted, err := h.ucDeleteGroup.Execute(ctx, usecasecameragroup.DeleteInput{
		GroupID:     req.GetGroupId(),
		OwnerUserID: req.GetOwnerUserId(),
	})
	if err != nil {
		if errors.Is(err, usecasecameragroup.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "camera group not found")
	}

	return &mediapb.DeleteCameraGroupResponse{Deleted: true}, nil
}

func mapMediaCameraGroup(item domainmedia.CameraGroup) *mediapb.CameraGroup {
	out := &mediapb.CameraGroup{
		Id:                 item.ID,
		Name:               item.Name,
		OwnerUserId:        item.OwnerUserID,
		DvrId:              item.DvrID,
		RecordingProfileId: item.RecordingProfileID,
		CameraIds:          append([]uint64(nil), item.CameraIDs...),
		SharedWithRole:     item.SharedWithRole,
		CreatedAt:          grpcshared.ToTimestamp(item.CreatedAt),
		UpdatedAt:          grpcshared.ToTimestamp(item.UpdatedAt),
	}
	if item.RecordingRetentionDays != 0 {
		out.RecordingRetentionDays = &item.RecordingRetentionDays
	}
	if item.SharedRoleID != 0 {
		out.SharedRoleId = &item.SharedRoleID
	}
	return out
}
