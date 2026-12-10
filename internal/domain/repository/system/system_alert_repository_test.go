package system

import "testing"

func TestSystemAlertRepository_InterfaceCompiles(t *testing.T) {
	var _ SystemAlertRepository = (SystemAlertRepository)(nil)
}
