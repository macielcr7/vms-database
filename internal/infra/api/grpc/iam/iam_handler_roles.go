package iam

import (
	"context"
	"errors"

	usecaserole "github.com/macielcr7/vms-database/internal/application/usecase/iam/role"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *IamHandler) ListRoles(ctx context.Context, req *iampb.ListRolesRequest) (*iampb.ListRolesResponse, error) {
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

	out, err := h.ucListRoles.Execute(ctx, usecaserole.ListInput{
		Filter: portsiam.RoleListFilter{
			Status:                  statusStr,
			Query:                   p.Query,
			DelegatedAssignableOnly: req.GetDelegatedAssignableOnly(),
		},
		Pagination: p,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &iampb.ListRolesResponse{
		Meta: &iampb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, r := range out.Items {
		resp.Items = append(resp.Items, mapIAMRole(r))
	}
	return resp, nil
}

func (h *IamHandler) GetRole(ctx context.Context, req *iampb.GetRoleRequest) (*iampb.GetRoleResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.RoleId == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_id is required")
	}
	r0, err := h.ucGetRole.Execute(ctx, usecaserole.GetInput{RoleID: req.RoleId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "role not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.GetRoleResponse{Role: mapIAMRole(r0)}, nil
}

func (h *IamHandler) CreateRole(ctx context.Context, req *iampb.CreateRoleRequest) (*iampb.CreateRoleResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := mapEntityStatusToDB(req.Status)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	r, err := h.ucCreateRole.Execute(ctx, usecaserole.CreateInput{
		Name:                req.Name,
		Description:         req.Description,
		Status:              statusStr,
		DelegatedAssignable: req.GetDelegatedAssignable(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "role already exists")
		}
		if errors.Is(err, usecaserole.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.CreateRoleResponse{Role: mapIAMRole(r)}, nil
}

func (h *IamHandler) UpdateRole(ctx context.Context, req *iampb.UpdateRoleRequest) (*iampb.UpdateRoleResponse, error) {
	if req == nil || req.RoleId == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_id is required")
	}

	var patch portsiam.RoleUpdatePatch
	if req.Name != nil {
		patch.Name = req.Name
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
	if req.DelegatedAssignable != nil {
		value := req.GetDelegatedAssignable()
		patch.DelegatedAssignable = &value
	}

	r, err := h.ucUpdateRole.Execute(ctx, usecaserole.UpdateInput{RoleID: req.RoleId, Patch: patch})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "role not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "conflict")
		}
		if errors.Is(err, usecaserole.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.UpdateRoleResponse{Role: mapIAMRole(r)}, nil
}

func (h *IamHandler) DeleteRole(ctx context.Context, req *iampb.DeleteRoleRequest) (*iampb.DeleteRoleResponse, error) {
	if req == nil || req.RoleId == 0 {
		return nil, status.Error(codes.InvalidArgument, "role_id is required")
	}
	deleted, err := h.ucDeleteRole.Execute(ctx, usecaserole.DeleteInput{RoleID: req.RoleId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "role not found")
	}
	return &iampb.DeleteRoleResponse{Deleted: true}, nil
}
