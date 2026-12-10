package iam

import "testing"

func TestPermissionRepository_InterfaceCompiles(t *testing.T) {
	var _ PermissionRepository = (PermissionRepository)(nil)
}
