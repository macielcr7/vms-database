package iam

import (
	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	usecaseexternalidentity "github.com/macielcr7/vms-database/internal/application/usecase/iam/externalidentity"
	usecaseidentityprovider "github.com/macielcr7/vms-database/internal/application/usecase/iam/identityprovider"
	usecasepermission "github.com/macielcr7/vms-database/internal/application/usecase/iam/permission"
	usecaserole "github.com/macielcr7/vms-database/internal/application/usecase/iam/role"
	usecaserolepermission "github.com/macielcr7/vms-database/internal/application/usecase/iam/rolepermission"
	usecaseserviceaccount "github.com/macielcr7/vms-database/internal/application/usecase/iam/serviceaccount"
	usecaseuser "github.com/macielcr7/vms-database/internal/application/usecase/iam/user"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	"google.golang.org/grpc"
)

type IamHandler struct {
	iampb.UnimplementedVmsDatabaseIamServiceServer

	ucListUsers                    usecaseuser.ListUseCase
	ucGetUser                      usecaseuser.GetUseCase
	ucCreateUser                   usecaseuser.CreateUseCase
	ucUpdateUser                   usecaseuser.UpdateUseCase
	ucDeleteUser                   usecaseuser.DeleteUseCase
	ucListServiceAccounts          usecaseserviceaccount.ListUseCase
	ucGetServiceAccount            usecaseserviceaccount.GetUseCase
	ucCreateServiceAccount         usecaseserviceaccount.CreateUseCase
	ucUpdateServiceAccount         usecaseserviceaccount.UpdateUseCase
	ucDeleteServiceAccount         usecaseserviceaccount.DeleteUseCase
	ucGetIdentityProvider          usecaseidentityprovider.GetByProviderKeyUseCase
	ucListIdentityProviders        usecaseidentityprovider.ListUseCase
	ucUpsertIdentityProvider       usecaseidentityprovider.UpsertUseCase
	ucRecordProviderConnectionTest usecaseidentityprovider.RecordConnectionTestUseCase
	ucListExternalIdentities       usecaseexternalidentity.ListUseCase
	ucGetExternalIdentityByID      usecaseexternalidentity.GetByIDUseCase
	ucGetExternalIdentityBySubject usecaseexternalidentity.GetByProviderSubjectUseCase
	ucGetExternalIdentityByUser    usecaseexternalidentity.GetByProviderUserUseCase
	ucRebindExternalIdentity       usecaseexternalidentity.RebindUseCase
	ucDeleteExternalIdentity       usecaseexternalidentity.DeleteUseCase
	ucUpsertExternalIdentity       usecaseexternalidentity.UpsertUseCase
	ucListRoles                    usecaserole.ListUseCase
	ucGetRole                      usecaserole.GetUseCase
	ucCreateRole                   usecaserole.CreateUseCase
	ucUpdateRole                   usecaserole.UpdateUseCase
	ucDeleteRole                   usecaserole.DeleteUseCase
	ucListPermissions              usecasepermission.ListUseCase
	ucGetPermission                usecasepermission.GetUseCase
	ucCreatePermission             usecasepermission.CreateUseCase
	ucUpdatePermission             usecasepermission.UpdateUseCase
	ucDeletePermission             usecasepermission.DeleteUseCase
	ucListRolePermissions          usecaserolepermission.ListUseCase
	ucListActiveRolePermissionKeys usecaserolepermission.ListActiveKeysUseCase
	ucGetRolePermission            usecaserolepermission.GetUseCase
	ucCreateRolePerm               usecaserolepermission.CreateUseCase
	ucUpdateRolePerm               usecaserolepermission.UpdateUseCase
	ucDeleteRolePerm               usecaserolepermission.DeleteUseCase
}

func NewIamHandler(
	usersRepo portsiam.UserRepository,
	serviceAccountsRepo portsiam.ServiceAccountRepository,
	identityProvidersRepo portsiam.IdentityProviderRepository,
	externalIdentitiesRepo portsiam.ExternalIdentityRepository,
	rolesRepo portsiam.RoleRepository,
	permsRepo portsiam.PermissionRepository,
	rolePermRepo portsiam.RolePermissionRepository,
	hasher portssecurity.PasswordHasher,
) *IamHandler {
	return &IamHandler{
		ucListUsers:                    usecaseuser.ListUseCase{Repo: usersRepo},
		ucGetUser:                      usecaseuser.GetUseCase{Repo: usersRepo},
		ucCreateUser:                   usecaseuser.CreateUseCase{Repo: usersRepo, Hasher: hasher},
		ucUpdateUser:                   usecaseuser.UpdateUseCase{Repo: usersRepo, Hasher: hasher},
		ucDeleteUser:                   usecaseuser.DeleteUseCase{Repo: usersRepo},
		ucListServiceAccounts:          usecaseserviceaccount.ListUseCase{Repo: serviceAccountsRepo},
		ucGetServiceAccount:            usecaseserviceaccount.GetUseCase{Repo: serviceAccountsRepo},
		ucCreateServiceAccount:         usecaseserviceaccount.CreateUseCase{Repo: serviceAccountsRepo, Hasher: hasher},
		ucUpdateServiceAccount:         usecaseserviceaccount.UpdateUseCase{Repo: serviceAccountsRepo, Hasher: hasher},
		ucDeleteServiceAccount:         usecaseserviceaccount.DeleteUseCase{Repo: serviceAccountsRepo},
		ucGetIdentityProvider:          usecaseidentityprovider.GetByProviderKeyUseCase{Repo: identityProvidersRepo},
		ucListIdentityProviders:        usecaseidentityprovider.ListUseCase{Repo: identityProvidersRepo},
		ucUpsertIdentityProvider:       usecaseidentityprovider.UpsertUseCase{Repo: identityProvidersRepo},
		ucRecordProviderConnectionTest: usecaseidentityprovider.RecordConnectionTestUseCase{Repo: identityProvidersRepo},
		ucListExternalIdentities:       usecaseexternalidentity.ListUseCase{Repo: externalIdentitiesRepo},
		ucGetExternalIdentityByID:      usecaseexternalidentity.GetByIDUseCase{Repo: externalIdentitiesRepo},
		ucGetExternalIdentityBySubject: usecaseexternalidentity.GetByProviderSubjectUseCase{Repo: externalIdentitiesRepo},
		ucGetExternalIdentityByUser:    usecaseexternalidentity.GetByProviderUserUseCase{Repo: externalIdentitiesRepo},
		ucRebindExternalIdentity:       usecaseexternalidentity.RebindUseCase{Repo: externalIdentitiesRepo},
		ucDeleteExternalIdentity:       usecaseexternalidentity.DeleteUseCase{Repo: externalIdentitiesRepo},
		ucUpsertExternalIdentity:       usecaseexternalidentity.UpsertUseCase{Repo: externalIdentitiesRepo},

		ucListRoles:  usecaserole.ListUseCase{Repo: rolesRepo},
		ucGetRole:    usecaserole.GetUseCase{Repo: rolesRepo},
		ucCreateRole: usecaserole.CreateUseCase{Repo: rolesRepo},
		ucUpdateRole: usecaserole.UpdateUseCase{Repo: rolesRepo},
		ucDeleteRole: usecaserole.DeleteUseCase{Repo: rolesRepo},

		ucListPermissions:  usecasepermission.ListUseCase{Repo: permsRepo},
		ucGetPermission:    usecasepermission.GetUseCase{Repo: permsRepo},
		ucCreatePermission: usecasepermission.CreateUseCase{Repo: permsRepo},
		ucUpdatePermission: usecasepermission.UpdateUseCase{Repo: permsRepo},
		ucDeletePermission: usecasepermission.DeleteUseCase{Repo: permsRepo},

		ucListRolePermissions:          usecaserolepermission.ListUseCase{Repo: rolePermRepo},
		ucListActiveRolePermissionKeys: usecaserolepermission.ListActiveKeysUseCase{Repo: rolePermRepo},
		ucGetRolePermission:            usecaserolepermission.GetUseCase{Repo: rolePermRepo},
		ucCreateRolePerm:               usecaserolepermission.CreateUseCase{Repo: rolePermRepo},
		ucUpdateRolePerm:               usecaserolepermission.UpdateUseCase{Repo: rolePermRepo},
		ucDeleteRolePerm:               usecaserolepermission.DeleteUseCase{Repo: rolePermRepo},
	}
}

func (h *IamHandler) Register(s *grpc.Server) {
	iampb.RegisterVmsDatabaseIamServiceServer(s, h)
}
