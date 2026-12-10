package iam

import (
	"context"
	"errors"

	usecasepermission "github.com/macielcr7/vms-database/internal/application/usecase/iam/permission"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *IamHandler) ListPermissions(ctx context.Context, req *iampb.ListPermissionsRequest) (*iampb.ListPermissionsResponse, error) {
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

	statusStr, err := mapEntityStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	out, err := h.ucListPermissions.Execute(ctx, usecasepermission.ListInput{
		Filter:     portsiam.PermissionListFilter{Status: statusStr, Query: p.Query},
		Pagination: p,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &iampb.ListPermissionsResponse{
		Meta: &iampb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, perm := range out.Items {
		resp.Items = append(resp.Items, mapIAMPermission(perm))
	}
	return resp, nil
}

func (h *IamHandler) GetPermission(ctx context.Context, req *iampb.GetPermissionRequest) (*iampb.GetPermissionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.PermissionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "permission_id is required")
	}
	p0, err := h.ucGetPermission.Execute(ctx, usecasepermission.GetInput{PermissionID: req.PermissionId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "permission not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.GetPermissionResponse{Permission: mapIAMPermission(p0)}, nil
}

func (h *IamHandler) CreatePermission(ctx context.Context, req *iampb.CreatePermissionRequest) (*iampb.CreatePermissionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := mapEntityStatusToDB(req.Status)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	perm, err := h.ucCreatePermission.Execute(ctx, usecasepermission.CreateInput{
		Permission:  req.Permission,
		Description: req.Description,
		Status:      statusStr,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "permission already exists")
		}
		if errors.Is(err, usecasepermission.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.CreatePermissionResponse{Permission: mapIAMPermission(perm)}, nil
}

func (h *IamHandler) UpdatePermission(ctx context.Context, req *iampb.UpdatePermissionRequest) (*iampb.UpdatePermissionResponse, error) {
	if req == nil || req.PermissionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "permission_id is required")
	}

	var patch portsiam.PermissionUpdatePatch
	if req.Permission != nil {
		patch.Permission = req.Permission
	}
	if req.Description != nil {
		patch.Description = req.Description
	}
	if req.Status != nil {
		statusStr, err := mapEntityStatusToDB(req.GetStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if statusStr != "" {
			patch.Status = &statusStr
		}
	}

	perm, err := h.ucUpdatePermission.Execute(ctx, usecasepermission.UpdateInput{PermissionID: req.PermissionId, Patch: patch})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "permission not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "conflict")
		}
		if errors.Is(err, usecasepermission.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.UpdatePermissionResponse{Permission: mapIAMPermission(perm)}, nil
}

func (h *IamHandler) DeletePermission(ctx context.Context, req *iampb.DeletePermissionRequest) (*iampb.DeletePermissionResponse, error) {
	if req == nil || req.PermissionId == 0 {
		return nil, status.Error(codes.InvalidArgument, "permission_id is required")
	}
	deleted, err := h.ucDeletePermission.Execute(ctx, usecasepermission.DeleteInput{PermissionID: req.PermissionId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "permission not found")
	}
	return &iampb.DeletePermissionResponse{Deleted: true}, nil
}
