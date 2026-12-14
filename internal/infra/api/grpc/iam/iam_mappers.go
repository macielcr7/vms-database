package iam

import (
	"fmt"

	iamdomain "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

func mapEntityStatusToDB(s iampb.EntityStatus) (string, error) {
	switch s {
	case iampb.EntityStatus_ENTITY_STATUS_UNSPECIFIED:
		return "", nil
	case iampb.EntityStatus_ENTITY_STATUS_ACTIVE:
		return "active", nil
	case iampb.EntityStatus_ENTITY_STATUS_INACTIVE:
		return "inactive", nil
	default:
		return "", fmt.Errorf("invalid EntityStatus: %v", s)
	}
}

func mapEntityStatusFromDB(s iamdomain.EntityStatus) iampb.EntityStatus {
	switch s {
	case iamdomain.EntityStatusActive:
		return iampb.EntityStatus_ENTITY_STATUS_ACTIVE
	case iamdomain.EntityStatusInactive:
		return iampb.EntityStatus_ENTITY_STATUS_INACTIVE
	default:
		return iampb.EntityStatus_ENTITY_STATUS_UNSPECIFIED
	}
}

func mapIAMUser(u iamdomain.User) *iampb.User {
	return &iampb.User{
		Id:                  u.ID,
		Username:            u.Username,
		Email:               u.Email,
		FullName:            u.FullName,
		RoleId:              u.RoleID,
		CondominiumId:       u.CondominiumID,
		Department:          u.Department,
		Phone:               u.Phone,
		AvatarUrl:           u.AvatarURL,
		Status:              mapEntityStatusFromDB(u.Status),
		LastLogin:           grpcshared.ToTimestamp(u.LastLogin),
		PasswordChangedAt:   grpcshared.ToTimestamp(u.PasswordChangedAt),
		ForcePasswordChange: u.ForcePasswordChange,
		AuthGeneration:      u.AuthGeneration,
		CreatedAt:           grpcshared.ToTimestamp(u.CreatedAt),
		UpdatedAt:           grpcshared.ToTimestamp(u.UpdatedAt),
	}
}

func mapIAMIdentityProvider(p iamdomain.IdentityProvider) *iampb.IdentityProvider {
	return &iampb.IdentityProvider{
		Id:                    p.ID,
		ProviderKey:           p.ProviderKey,
		Name:                  p.Name,
		ProviderType:          p.Type,
		IssuerUrl:             p.IssuerURL,
		ClientId:              p.ClientID,
		ClientSecret:          p.ClientSecret,
		RedirectUrl:           p.RedirectURL,
		Scopes:                p.Scopes,
		AllowEmailLinking:     p.AllowEmailLinking,
		AllowedEmailDomains:   p.AllowedEmailDomains,
		RequiredClaims:        mapIAMIdentityProviderRequiredClaims(p.RequiredClaims),
		SyncEmail:             p.SyncEmail,
		SyncFullName:          p.SyncFullName,
		SyncRole:              p.SyncRole,
		DepartmentClaimKey:    p.DepartmentClaimKey,
		HasClientSecret:       p.ClientSecret != "",
		Status:                mapEntityStatusFromDB(p.Status),
		MetadataOnly:          p.MetadataOnly,
		LastTestAt:            grpcshared.ToTimestamp(p.LastTestAt),
		LastTestSuccess:       p.LastTestSuccess,
		LastTestMessage:       p.LastTestMessage,
		CredentialUnavailable: p.CredentialUnavailable,
		CreatedAt:             grpcshared.ToTimestamp(p.CreatedAt),
		UpdatedAt:             grpcshared.ToTimestamp(p.UpdatedAt),
		RoleClaimKey:          p.RoleClaimKey,
		DefaultRoleId:         p.DefaultRoleID,
		RoleMappings:          mapIAMIdentityProviderRoleMappings(p.RoleMappings),
	}
}

func mapIAMIdentityProviderRoleMappings(items []iamdomain.IdentityProviderRoleMapping) []*iampb.IdentityProviderRoleMapping {
	if len(items) == 0 {
		return nil
	}
	out := make([]*iampb.IdentityProviderRoleMapping, 0, len(items))
	for _, item := range items {
		out = append(out, &iampb.IdentityProviderRoleMapping{
			ClaimValue: item.ClaimValue,
			RoleId:     item.RoleID,
		})
	}
	return out
}

func mapIAMIdentityProviderRequiredClaims(items []iamdomain.IdentityProviderRequiredClaim) []*iampb.IdentityProviderRequiredClaim {
	if len(items) == 0 {
		return nil
	}
	out := make([]*iampb.IdentityProviderRequiredClaim, 0, len(items))
	for _, item := range items {
		out = append(out, &iampb.IdentityProviderRequiredClaim{
			ClaimKey:      item.ClaimKey,
			AllowedValues: item.AllowedValues,
		})
	}
	return out
}

func mapIAMExternalIdentity(e iamdomain.ExternalIdentity) *iampb.ExternalIdentity {
	return &iampb.ExternalIdentity{
		Id:                 e.ID,
		IdentityProviderId: e.IdentityProviderID,
		UserId:             e.UserID,
		ExternalSubject:    e.ExternalSubject,
		ExternalEmail:      e.ExternalEmail,
		ExternalName:       e.ExternalName,
		LastLoginAt:        grpcshared.ToTimestamp(e.LastLoginAt),
		CreatedAt:          grpcshared.ToTimestamp(e.CreatedAt),
		UpdatedAt:          grpcshared.ToTimestamp(e.UpdatedAt),
		ProviderKey:        e.ProviderKey,
		ProviderName:       e.ProviderName,
		UserEmail:          e.UserEmail,
		UserFullName:       e.UserFullName,
		UserStatus:         mapEntityStatusFromDB(e.UserStatus),
	}
}

func mapIAMServiceAccount(in iamdomain.ServiceAccount) *iampb.ServiceAccount {
	return &iampb.ServiceAccount{
		Id:              in.ID,
		ClientId:        in.ClientID,
		Name:            in.Name,
		Description:     in.Description,
		RoleId:          in.RoleID,
		Status:          mapEntityStatusFromDB(in.Status),
		LastUsedAt:      grpcshared.ToTimestamp(in.LastUsedAt),
		CreatedAt:       grpcshared.ToTimestamp(in.CreatedAt),
		UpdatedAt:       grpcshared.ToTimestamp(in.UpdatedAt),
		HasClientSecret: in.HasClientSecret,
	}
}

func mapIAMRole(r iamdomain.Role) *iampb.Role {
	return &iampb.Role{
		Id:                  r.ID,
		Name:                r.Name,
		Description:         r.Description,
		Status:              mapEntityStatusFromDB(r.Status),
		DelegatedAssignable: r.DelegatedAssignable,
		CreatedAt:           grpcshared.ToTimestamp(r.CreatedAt),
	}
}

func mapIAMPermission(p iamdomain.Permission) *iampb.Permission {
	return &iampb.Permission{
		Id:          p.ID,
		Permission:  p.Permission,
		Description: p.Description,
		Status:      mapEntityStatusFromDB(p.Status),
		CreatedAt:   grpcshared.ToTimestamp(p.CreatedAt),
	}
}

func mapIAMRolePermission(rp iamdomain.RolePermission) *iampb.RolePermission {
	return &iampb.RolePermission{
		Id:           rp.ID,
		RoleId:       rp.RoleID,
		PermissionId: rp.PermissionID,
		GrantedBy:    rp.GrantedBy,
		CreatedAt:    grpcshared.ToTimestamp(rp.CreatedAt),
	}
}
