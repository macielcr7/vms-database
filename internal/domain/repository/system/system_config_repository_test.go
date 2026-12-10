package system

import "testing"

func TestSystemConfigRepository_InterfaceCompiles(t *testing.T) {
	var _ SystemConfigRepository = (SystemConfigRepository)(nil)
}
