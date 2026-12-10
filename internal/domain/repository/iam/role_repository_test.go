package iam

import "testing"

func TestRoleRepository_InterfaceCompiles(t *testing.T) {
	var _ RoleRepository = (RoleRepository)(nil)
}
