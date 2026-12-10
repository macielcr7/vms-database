package common

import "testing"

func TestCommonErrors_Declared(t *testing.T) {
	if ErrNotFound == nil || ErrConflict == nil || ErrForbidden == nil {
		t.Fatalf("expected common errors to be declared")
	}
}
