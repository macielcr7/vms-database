package auth

import "testing"

func TestErrors_exist(t *testing.T) {
	if ErrInvalidInput == nil || ErrInvalidCredentials == nil || ErrUserInactive == nil || ErrNotFound == nil {
		t.Fatalf("expected errors to exist")
	}
}
