package time

import "testing"

func TestClock_InterfaceCompiles(t *testing.T) {
	var _ Clock = (Clock)(nil)
}
