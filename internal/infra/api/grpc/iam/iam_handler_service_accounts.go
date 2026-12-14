package iam

import (
	"context"
	"errors"

	usecaseserviceaccount "github.com/macielcr7/vms-database/internal/application/usecase/iam/serviceaccount"
	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *IamHandler) ListServiceAccounts(ctx context.Context, req *iampb.ListServiceAccountsRequest) (*iampb.ListServiceAccountsResponse, error) {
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

	out, err := h.ucListServiceAccounts.Execute(ctx, usecaseserviceaccount.ListInput{
		Filter: portsiam.ServiceAccountListFilter{
			RoleID:                  req.GetRoleId(),
			Status:                  statusStr,
			Query:                   p.Query,
			DelegatedAssignableOnly: req.GetDelegatedAssignableOnly(),
		},
		Pagination: p,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &iampb.ListServiceAccountsResponse{
		Meta: &iampb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, mapIAMServiceAccount(item))
	}
	return resp, nil
}

func (h *IamHandler) GetServiceAccount(ctx context.Context, req *iampb.GetServiceAccountRequest) (*iampb.GetServiceAccountResponse, error) {
	if req == nil || req.ServiceAccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "service_account_id is required")
	}
	item, err := h.ucGetServiceAccount.Execute(ctx, usecaseserviceaccount.GetInput{ServiceAccountID: req.ServiceAccountId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "service account not found")
		}
		if errors.Is(err, usecaseserviceaccount.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.GetServiceAccountResponse{ServiceAccount: mapIAMServiceAccount(item)}, nil
}

func (h *IamHandler) CreateServiceAccount(ctx context.Context, req *iampb.CreateServiceAccountRequest) (*iampb.CreateServiceAccountResponse, error) {
	item, err := h.createServiceAccount(ctx, req, nil)
	if err != nil {
		return nil, err
	}
	return &iampb.CreateServiceAccountResponse{ServiceAccount: item}, nil
}

func (h *IamHandler) createServiceAccount(ctx context.Context, req *iampb.CreateServiceAccountRequest, issuance *domainid.ExecutionRef) (*iampb.ServiceAccount, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	statusStr, err := mapEntityStatusToDB(req.Status)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	item, err := h.ucCreateServiceAccount.Execute(ctx, usecaseserviceaccount.CreateInput{
		ClientID:       req.GetClientId(),
		ClientSecret:   req.GetClientSecret(),
		Name:           req.GetName(),
		Description:    req.GetDescription(),
		RoleID:         req.GetRoleId(),
		Status:         statusStr,
		SecretIssuance: issuance,
	})
	if err != nil {
		if errors.Is(err, domainid.ErrExecutionNotOwned) {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "service account already exists")
		}
		if errors.Is(err, usecaseserviceaccount.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return mapIAMServiceAccount(item), nil
}

func (h *IamHandler) UpdateServiceAccount(ctx context.Context, req *iampb.UpdateServiceAccountRequest) (*iampb.UpdateServiceAccountResponse, error) {
	if req == nil || req.ServiceAccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "service_account_id is required")
	}

	var patch usecaseserviceaccount.UpdatePatch
	if req.ClientSecret != nil {
		value := req.GetClientSecret()
		patch.ClientSecret = &value
	}
	if req.Name != nil {
		value := req.GetName()
		patch.Name = &value
	}
	if req.Description != nil {
		value := req.GetDescription()
		patch.Description = &value
	}
	if req.RoleId != nil {
		value := req.GetRoleId()
		patch.RoleID = &value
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

	item, err := h.ucUpdateServiceAccount.Execute(ctx, usecaseserviceaccount.UpdateInput{
		ServiceAccountID: req.ServiceAccountId,
		Patch:            patch,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "service account not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "conflict")
		}
		if errors.Is(err, usecaseserviceaccount.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &iampb.UpdateServiceAccountResponse{ServiceAccount: mapIAMServiceAccount(item)}, nil
}

func (h *IamHandler) DeleteServiceAccount(ctx context.Context, req *iampb.DeleteServiceAccountRequest) (*iampb.DeleteServiceAccountResponse, error) {
	if req == nil || req.ServiceAccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "service_account_id is required")
	}
	deleted, err := h.ucDeleteServiceAccount.Execute(ctx, usecaseserviceaccount.DeleteInput{ServiceAccountID: req.ServiceAccountId})
	if err != nil {
		if errors.Is(err, usecaseserviceaccount.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "service account not found")
	}
	return &iampb.DeleteServiceAccountResponse{Deleted: true}, nil
}

func (h *IamHandler) RotateServiceAccountSecret(ctx context.Context, req *iampb.RotateServiceAccountSecretRequest) (*iampb.RotateServiceAccountSecretResponse, error) {
	item, err := h.rotateServiceAccountSecret(ctx, req, nil)
	if err != nil {
		return nil, err
	}
	return &iampb.RotateServiceAccountSecretResponse{ServiceAccount: item}, nil
}

func (h *IamHandler) rotateServiceAccountSecret(ctx context.Context, req *iampb.RotateServiceAccountSecretRequest, issuance *domainid.ExecutionRef) (*iampb.ServiceAccount, error) {
	if req == nil || req.ServiceAccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "service_account_id is required")
	}
	item, err := h.ucUpdateServiceAccount.Execute(ctx, usecaseserviceaccount.UpdateInput{
		ServiceAccountID: req.ServiceAccountId,
		SecretIssuance:   issuance,
		Patch: usecaseserviceaccount.UpdatePatch{
			ClientSecret: func(value string) *string { return &value }(req.GetClientSecret()),
		},
	})
	if err != nil {
		if errors.Is(err, domainid.ErrExecutionNotOwned) {
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "service account not found")
		}
		if errors.Is(err, usecaseserviceaccount.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return mapIAMServiceAccount(item), nil
}

func (h *IamHandler) IssueServiceAccountSecret(ctx context.Context, req *iampb.IssueServiceAccountSecretRequest) (*iampb.IssueServiceAccountSecretResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	ref, err := domainid.NewAcquireParams(domainid.AcquireParams{
		Scope: req.GetScope(), Key: req.GetIdempotencyKey(), OwnerToken: req.GetOwnerToken(),
	})
	if err != nil {
		return nil, grpcshared.InvalidArgument(err)
	}
	issuance := &domainid.ExecutionRef{Scope: ref.Scope, Key: ref.Key, OwnerToken: ref.OwnerToken}
	var item *iampb.ServiceAccount
	switch mutation := req.GetMutation().(type) {
	case *iampb.IssueServiceAccountSecretRequest_Create:
		item, err = h.createServiceAccount(ctx, mutation.Create, issuance)
	case *iampb.IssueServiceAccountSecretRequest_Rotate:
		item, err = h.rotateServiceAccountSecret(ctx, mutation.Rotate, issuance)
	default:
		return nil, status.Error(codes.InvalidArgument, "mutation is required")
	}
	if err != nil {
		return nil, err
	}
	return &iampb.IssueServiceAccountSecretResponse{ServiceAccount: item}, nil
}
