package mysql

import "testing"

func TestNew(t *testing.T) {
	_ = New(nil)
}
