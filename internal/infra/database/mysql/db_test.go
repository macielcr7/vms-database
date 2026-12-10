package mysql

import "testing"

func TestOpen_InvalidDSN(t *testing.T) {
	_, err := Open("invalid")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
