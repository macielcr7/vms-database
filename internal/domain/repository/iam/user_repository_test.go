package iam

import "testing"

func TestUserRepository_InterfaceCompiles(t *testing.T) {
	var _ UserRepository = (UserRepository)(nil)
}
