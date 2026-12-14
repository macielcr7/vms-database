package iam

import (
	"context"
	"errors"

	usecaserolepermission "github.com/macielcr7/vms-database/internal/application/usecase/iam/rolepermission"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *IamHandler) ListRolePermissions(ctx context.Context, req *iampb.ListRolePermissionsRequest) (*iampb.ListRolePermissionsResponse, error) {
	var p portscommon.Pagination
	if req != nil && req.Pagination != nil {
		p = portscommon.Pagination{
			Page:    int(req.Pagination.Page),
			PerPage: int(req.Pagination.PerPage),
			Sort:    req.Pagination.Sort,
			Order:   req.Pagination.Order,
			Query:   req.Pagination.Query,
		}
	}

	out, err := h.ucListRolePermissions.Execute(ctx, usecaserolepermission.ListInput{
		Filter: portsiam.RolePermissionListFilter{
			RoleID:       req.GetRoleId(),
			PermissionID: req.GetPermissionId(),
		},
		Pagination: p,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &iampb.ListRolePermissionsResponse{
		Meta: &iampb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, rp := range out.Items {
		resp.Items = append(resp.Items, mapIAMRolePermission(rp))
	}
	return resp, nil
}

// ListActiveRolePermissionKeys returns a page of key names for a role's active permissions.
func (h *IamHandler) ListActiveRolePermissionKeys(ctx context.Context, req *iampb.ListActiveRolePermissionKeysRequest) (*iampb.ListActiveRolePermissionKeysResponse, error) {
	out, err := h.ucListActiveRolePermissionKeys.Execute(ctx, req.GetRoleId(), req.GetAfterPermissionId())
	if err != nil {
		if errors.Is(err, usecaserolepermission.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.ListActiveRolePermissionKeysResponse{
		PermissionKeys:        out.Keys,
		NextAfterPermissionId: out.NextAfterPermissionID,
	}, nil
}

func (h *IamHandler) GetRolePermission(ctx context.Context, req *iampb.GetRolePermissionRequest) (*iampb.GetRolePermissionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.RolePermissionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_permission_id is required")
	}
	rp, err := h.ucGetRolePermission.Execute(ctx, usecaserolepermission.GetInput{RolePermissionID: req.RolePermissionId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "role permission not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.GetRolePermissionResponse{RolePermission: mapIAMRolePermission(rp)}, nil
}

func (h *IamHandler) CreateRolePermission(ctx context.Context, req *iampb.CreateRolePermissionRequest) (*iampb.CreateRolePermissionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	rp, err := h.ucCreateRolePerm.Execute(ctx, usecaserolepermission.CreateInput{
		RoleID:       req.RoleId,
		PermissionID: req.PermissionId,
		GrantedBy:    req.GrantedBy,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "role_permission already exists")
		}
		if errors.Is(err, usecaserolepermission.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.CreateRolePermissionResponse{RolePermission: mapIAMRolePermission(rp)}, nil
}

func (h *IamHandler) UpdateRolePermission(ctx context.Context, req *iampb.UpdateRolePermissionRequest) (*iampb.UpdateRolePermissionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.RolePermissionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_permission_id is required")
	}
	patch := portsiam.RolePermissionUpdatePatch{}
	if req.RoleId != nil {
		v := req.GetRoleId()
		patch.RoleID = &v
	}
	if req.PermissionId != nil {
		v := req.GetPermissionId()
		patch.PermissionID = &v
	}
	if req.GrantedBy != nil {
		v := req.GetGrantedBy()
		patch.GrantedBy = &v
	}
	rp, err := h.ucUpdateRolePerm.Execute(ctx, usecaserolepermission.UpdateInput{RolePermissionID: req.RolePermissionId, Patch: patch})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "role permission not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "role permission already exists")
		}
		if errors.Is(err, usecaserolepermission.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.UpdateRolePermissionResponse{RolePermission: mapIAMRolePermission(rp)}, nil
}

func (h *IamHandler) DeleteRolePermission(ctx context.Context, req *iampb.DeleteRolePermissionRequest) (*iampb.DeleteRolePermissionResponse, error) {
	if req == nil || req.RolePermissionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_permission_id is required")
	}
	deleted, err := h.ucDeleteRolePerm.Execute(ctx, usecaserolepermission.DeleteInput{RolePermissionID: req.RolePermissionId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "role_permission not found")
	}
	return &iampb.DeleteRolePermissionResponse{Deleted: true}, nil
}
