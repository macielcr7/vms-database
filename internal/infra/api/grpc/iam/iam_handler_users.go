package iam

import (
	"context"
	"errors"

	usecaseuser "github.com/macielcr7/vms-database/internal/application/usecase/iam/user"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *IamHandler) ListUsers(ctx context.Context, req *iampb.ListUsersRequest) (*iampb.ListUsersResponse, error) {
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
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	out, err := h.ucListUsers.Execute(ctx, usecaseuser.ListInput{
		Filter: portsiam.UserListFilter{
			RoleID:                  req.GetRoleId(),
			CondominiumID:           condominiumID,
			Status:                  statusStr,
			Query:                   p.Query,
			DelegatedAssignableOnly: req.GetDelegatedAssignableOnly(),
		},
		Pagination: p,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &iampb.ListUsersResponse{
		Meta: &iampb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, u := range out.Items {
		resp.Items = append(resp.Items, mapIAMUser(u))
	}
	return resp, nil
}

func (h *IamHandler) GetUser(ctx context.Context, req *iampb.GetUserRequest) (*iampb.GetUserResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.UserId == 0 {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	u, err := h.ucGetUser.Execute(ctx, usecaseuser.GetInput{UserID: req.UserId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), u.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.GetUserResponse{User: mapIAMUser(u)}, nil
}

func (h *IamHandler) CreateUser(ctx context.Context, req *iampb.CreateUserRequest) (*iampb.CreateUserResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := mapEntityStatusToDB(req.Status)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	u, err := h.ucCreateUser.Execute(ctx, usecaseuser.CreateInput{
		Username:            req.Username,
		Email:               req.Email,
		Password:            req.Password,
		FullName:            req.FullName,
		RoleID:              req.RoleId,
		CondominiumID:       condominiumID,
		Department:          req.Department,
		Phone:               req.Phone,
		AvatarURL:           req.AvatarUrl,
		Status:              statusStr,
		ForcePasswordChange: req.ForcePasswordChange,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "user already exists")
		}
		if errors.Is(err, usecaseuser.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.CreateUserResponse{User: mapIAMUser(u)}, nil
}

func (h *IamHandler) UpdateUser(ctx context.Context, req *iampb.UpdateUserRequest) (*iampb.UpdateUserResponse, error) {
	if req == nil || req.UserId == 0 {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}

	var patch usecaseuser.UpdatePatch
	current, err := h.ucGetUser.Execute(ctx, usecaseuser.GetInput{UserID: req.UserId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if req.Username != nil {
		patch.Username = req.Username
	}
	if req.Email != nil {
		patch.Email = req.Email
	}
	if req.Password != nil {
		v := req.GetPassword()
		patch.Password = &v
	}
	if req.FullName != nil {
		patch.FullName = req.FullName
	}
	if req.RoleId != nil {
		v := req.GetRoleId()
		patch.RoleID = &v
	}
	if req.CondominiumId != nil {
		condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		patch.CondominiumID = &condominiumID
	}
	if req.Department != nil {
		patch.Department = req.Department
	}
	if req.Phone != nil {
		patch.Phone = req.Phone
	}
	if req.AvatarUrl != nil {
		patch.AvatarURL = req.AvatarUrl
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
	if req.ForcePasswordChange != nil {
		v := req.GetForcePasswordChange()
		patch.ForcePasswordChange = &v
	}

	if req.GetPasswordSessionId() != 0 && req.GetContext().GetUserId() != req.UserId {
		return nil, status.Error(codes.PermissionDenied, "password session must belong to the caller")
	}
	u, err := h.ucUpdateUser.Execute(ctx, usecaseuser.UpdateInput{
		UserID: req.UserId, PasswordSessionID: req.GetPasswordSessionId(), Patch: patch,
	})
	if err != nil {
		if errors.Is(err, portsiam.ErrSessionAuthorizationChanged) {
			return nil, status.Error(codes.Unauthenticated, "session no longer active")
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "conflict")
		}
		if errors.Is(err, usecaseuser.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.UpdateUserResponse{User: mapIAMUser(u)}, nil
}

func (h *IamHandler) DeleteUser(ctx context.Context, req *iampb.DeleteUserRequest) (*iampb.DeleteUserResponse, error) {
	if req == nil || req.UserId == 0 {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	current, err := h.ucGetUser.Execute(ctx, usecaseuser.GetInput{UserID: req.UserId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "user not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	deleted, err := h.ucDeleteUser.Execute(ctx, usecaseuser.DeleteInput{UserID: req.UserId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "user not found")
	}
	return &iampb.DeleteUserResponse{Deleted: true}, nil
}
