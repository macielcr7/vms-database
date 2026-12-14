package iam

import (
	"context"
	"errors"

	usecaseexternalidentity "github.com/macielcr7/vms-database/internal/application/usecase/iam/externalidentity"
	usecaseidentityprovider "github.com/macielcr7/vms-database/internal/application/usecase/iam/identityprovider"
	iamdomain "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *IamHandler) GetIdentityProviderByProviderKey(ctx context.Context, req *iampb.GetIdentityProviderByProviderKeyRequest) (*iampb.GetIdentityProviderResponse, error) {
	if req == nil || req.GetProviderKey() == "" {
		return nil, status.Error(codes.InvalidArgument, "provider_key is required")
	}

	item, err := h.ucGetIdentityProvider.Execute(ctx, usecaseidentityprovider.GetByProviderKeyInput{
		ProviderKey: req.GetProviderKey(),
	})
	if err != nil {
		return nil, mapIdentityProviderError(err)
	}

	return &iampb.GetIdentityProviderResponse{IdentityProvider: mapIAMIdentityProvider(item)}, nil
}

func (h *IamHandler) ListIdentityProviders(ctx context.Context, req *iampb.ListIdentityProvidersRequest) (*iampb.ListIdentityProvidersResponse, error) {
	items, err := h.ucListIdentityProviders.Execute(ctx)
	if err != nil {
		return nil, mapIdentityProviderError(err)
	}

	resp := &iampb.ListIdentityProvidersResponse{}
	for _, item := range items {
		if req != nil && req.GetStatus() != iampb.EntityStatus_ENTITY_STATUS_UNSPECIFIED {
			statusStr, err := mapEntityStatusToDB(req.GetStatus())
			if err != nil {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
			if string(item.Status) != statusStr {
				continue
			}
		}
		resp.Items = append(resp.Items, mapIAMIdentityProvider(item))
	}
	return resp, nil
}

func (h *IamHandler) UpsertIdentityProvider(ctx context.Context, req *iampb.UpsertIdentityProviderRequest) (*iampb.UpsertIdentityProviderResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := mapEntityStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	item, err := h.ucUpsertIdentityProvider.Execute(ctx, usecaseidentityprovider.UpsertInput{
		CreateOnly:                    req.GetCreateOnly(),
		UpdateOnly:                    req.GetUpdateOnly(),
		ProviderKey:                   req.GetProviderKey(),
		Name:                          req.GetName(),
		Type:                          req.GetProviderType(),
		IssuerURL:                     req.GetIssuerUrl(),
		ClientID:                      req.GetClientId(),
		ClientSecret:                  req.ClientSecret,
		RedirectURL:                   req.GetRedirectUrl(),
		Scopes:                        req.GetScopes(),
		AllowEmailLinking:             req.GetAllowEmailLinking(),
		AllowedEmailDomains:           req.GetAllowedEmailDomains(),
		RequiredClaims:                toDomainIdentityProviderRequiredClaims(req.GetRequiredClaims()),
		SyncEmail:                     req.GetSyncEmail(),
		SyncFullName:                  req.GetSyncFullName(),
		SyncRole:                      req.GetSyncRole(),
		DepartmentClaimKey:            req.GetDepartmentClaimKey(),
		RoleClaimKey:                  req.GetRoleClaimKey(),
		DefaultRoleID:                 req.GetDefaultRoleId(),
		RoleMappings:                  toDomainIdentityProviderRoleMappings(req.GetRoleMappings()),
		ApplyEmailLinkingPolicy:       req.GetApplyEmailLinkingPolicy(),
		ApplyAllowedEmailDomainPolicy: req.GetApplyAllowedEmailDomainPolicy(),
		ApplyRequiredClaimsPolicy:     req.GetApplyRequiredClaimsPolicy(),
		ApplyProfileSyncPolicy:        req.GetApplyProfileSyncPolicy(),
		ApplyRoleMappingConfig:        req.GetApplyRoleMappingConfig(),
		Status:                        statusStr,
	})
	if err != nil {
		if req.GetCreateOnly() && errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "identity provider key already exists")
		}
		return nil, mapIdentityProviderError(err)
	}

	return &iampb.UpsertIdentityProviderResponse{IdentityProvider: mapIAMIdentityProvider(item)}, nil
}

func (h *IamHandler) RecordIdentityProviderConnectionTest(ctx context.Context, req *iampb.RecordIdentityProviderConnectionTestRequest) (*iampb.RecordIdentityProviderConnectionTestResponse, error) {
	if req == nil || req.GetTestedAt() == nil || req.GetTestedAt().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "valid tested_at is required")
	}
	err := h.ucRecordProviderConnectionTest.Execute(ctx, usecaseidentityprovider.RecordConnectionTestInput{
		ProviderKey: req.GetProviderKey(),
		TestedAt:    grpcshared.FromTimestamp(req.GetTestedAt()),
		Success:     req.GetSuccess(),
		Message:     req.GetMessage(),
	})
	if err != nil {
		return nil, mapIdentityProviderError(err)
	}
	return &iampb.RecordIdentityProviderConnectionTestResponse{}, nil
}

func mapIdentityProviderError(err error) error {
	switch {
	case errors.Is(err, portscommon.ErrNotFound):
		return status.Error(codes.NotFound, "identity provider not found")
	case errors.Is(err, portscommon.ErrConflict):
		return status.Error(codes.FailedPrecondition, "identity provider conflict")
	case errors.Is(err, portsiam.ErrIdentityProviderSecretUnavailable):
		return status.Error(codes.Unavailable, "identity provider client secret unavailable")
	case errors.Is(err, usecaseidentityprovider.ErrInvalidInput):
		return grpcshared.InvalidArgument(err)
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func toDomainIdentityProviderRoleMappings(items []*iampb.IdentityProviderRoleMapping) []iamdomain.IdentityProviderRoleMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]iamdomain.IdentityProviderRoleMapping, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, iamdomain.IdentityProviderRoleMapping{
			ClaimValue: item.GetClaimValue(),
			RoleID:     item.GetRoleId(),
		})
	}
	return out
}

func toDomainIdentityProviderRequiredClaims(items []*iampb.IdentityProviderRequiredClaim) []iamdomain.IdentityProviderRequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]iamdomain.IdentityProviderRequiredClaim, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, iamdomain.IdentityProviderRequiredClaim{
			ClaimKey:      item.GetClaimKey(),
			AllowedValues: item.GetAllowedValues(),
		})
	}
	return out
}

func (h *IamHandler) ListExternalIdentities(ctx context.Context, req *iampb.ListExternalIdentitiesRequest) (*iampb.ListExternalIdentitiesResponse, error) {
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

	out, err := h.ucListExternalIdentities.Execute(ctx, usecaseexternalidentity.ListInput{
		Filter: portsiam.ExternalIdentityListFilter{
			IdentityProviderID:      req.GetIdentityProviderId(),
			Query:                   p.Query,
			DelegatedAssignableOnly: req.GetDelegatedAssignableOnly(),
		},
		Pagination: p,
	})
	if err != nil {
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &iampb.ListExternalIdentitiesResponse{
		UniqueUsers: out.UniqueUsers,
		Meta: &iampb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, mapIAMExternalIdentity(item))
	}
	return resp, nil
}

func (h *IamHandler) GetExternalIdentity(ctx context.Context, req *iampb.GetExternalIdentityRequest) (*iampb.GetExternalIdentityResponse, error) {
	if req == nil || req.GetExternalIdentityId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "external_identity_id is required")
	}

	item, err := h.ucGetExternalIdentityByID.Execute(ctx, usecaseexternalidentity.GetByIDInput{
		ExternalIdentityID: req.GetExternalIdentityId(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "external identity not found")
		}
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.GetExternalIdentityResponse{ExternalIdentity: mapIAMExternalIdentity(item)}, nil
}

func (h *IamHandler) GetExternalIdentityByProviderSubject(ctx context.Context, req *iampb.GetExternalIdentityByProviderSubjectRequest) (*iampb.GetExternalIdentityResponse, error) {
	if req == nil || req.GetIdentityProviderId() == 0 || req.GetExternalSubject() == "" {
		return nil, status.Error(codes.InvalidArgument, "identity_provider_id and external_subject are required")
	}

	item, err := h.ucGetExternalIdentityBySubject.Execute(ctx, usecaseexternalidentity.GetByProviderSubjectInput{
		IdentityProviderID: req.GetIdentityProviderId(),
		Subject:            req.GetExternalSubject(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "external identity not found")
		}
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.GetExternalIdentityResponse{ExternalIdentity: mapIAMExternalIdentity(item)}, nil
}

func (h *IamHandler) GetExternalIdentityByProviderUser(ctx context.Context, req *iampb.GetExternalIdentityByProviderUserRequest) (*iampb.GetExternalIdentityResponse, error) {
	if req == nil || req.GetIdentityProviderId() == 0 || req.GetUserId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "identity_provider_id and user_id are required")
	}

	item, err := h.ucGetExternalIdentityByUser.Execute(ctx, usecaseexternalidentity.GetByProviderUserInput{
		IdentityProviderID: req.GetIdentityProviderId(),
		UserID:             req.GetUserId(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "external identity not found")
		}
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.GetExternalIdentityResponse{ExternalIdentity: mapIAMExternalIdentity(item)}, nil
}

func (h *IamHandler) RebindExternalIdentity(ctx context.Context, req *iampb.RebindExternalIdentityRequest) (*iampb.RebindExternalIdentityResponse, error) {
	if req == nil || req.GetExternalIdentityId() == 0 || req.GetUserId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "external_identity_id and user_id are required")
	}

	item, err := h.ucRebindExternalIdentity.Execute(ctx, usecaseexternalidentity.RebindInput{
		ExternalIdentityID: req.GetExternalIdentityId(),
		UserID:             req.GetUserId(),
		ExpectedUserID:     req.GetExpectedUserId(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "external identity not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "external identity conflict")
		}
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.RebindExternalIdentityResponse{ExternalIdentity: mapIAMExternalIdentity(item)}, nil
}

func (h *IamHandler) DeleteExternalIdentity(ctx context.Context, req *iampb.DeleteExternalIdentityRequest) (*iampb.DeleteExternalIdentityResponse, error) {
	if req == nil || req.GetExternalIdentityId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "external_identity_id is required")
	}

	err := h.ucDeleteExternalIdentity.Execute(ctx, usecaseexternalidentity.DeleteInput{
		ExternalIdentityID: req.GetExternalIdentityId(),
		ExpectedUserID:     req.GetExpectedUserId(),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "external identity not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "external identity conflict")
		}
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.DeleteExternalIdentityResponse{Deleted: true}, nil
}

func (h *IamHandler) UpsertExternalIdentity(ctx context.Context, req *iampb.UpsertExternalIdentityRequest) (*iampb.UpsertExternalIdentityResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucUpsertExternalIdentity.Execute(ctx, usecaseexternalidentity.UpsertInput{
		CreateOnly:                 req.GetCreateOnly(),
		ExpectedExternalIdentityID: req.GetExpectedExternalIdentityId(),
		ExpectedIssuer:             req.GetExpectedIssuer(),
		IdentityProviderID:         req.GetIdentityProviderId(),
		UserID:                     req.GetUserId(),
		Subject:                    req.GetExternalSubject(),
		Email:                      req.GetExternalEmail(),
		FullName:                   req.GetExternalName(),
		LastLoginAt:                grpcshared.FromTimestamp(req.GetLastLoginAt()),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "identity provider or user not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.FailedPrecondition, "external identity conflict")
		}
		if errors.Is(err, usecaseexternalidentity.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &iampb.UpsertExternalIdentityResponse{ExternalIdentity: mapIAMExternalIdentity(item)}, nil
}
