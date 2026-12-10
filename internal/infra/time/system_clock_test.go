package time

import "testing"

func TestSystemClock_Now(t *testing.T) {
	_ = SystemClock{}.Now()
}
