package iam

import "testing"

func TestRolePermissionRepository_InterfaceCompiles(t *testing.T) {
	var _ RolePermissionRepository = (RolePermissionRepository)(nil)
}
