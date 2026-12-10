package mysql

import "testing"

func TestIsDuplicateKeyErr(t *testing.T) {
	_ = isDuplicateKeyErr(nil)
}
