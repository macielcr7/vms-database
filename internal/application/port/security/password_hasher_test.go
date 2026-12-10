package security

import "testing"

func TestPasswordHasher_InterfaceCompiles(t *testing.T) {
	var _ PasswordHasher = (PasswordHasher)(nil)
}
