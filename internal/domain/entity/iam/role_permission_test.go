package iam

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewRolePermission_FieldErrors(t *testing.T) {
	_, err := NewRolePermission(NewRolePermissionParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["role_id"] != "required" {
		t.Fatalf("role_id=%q want %q", fe["role_id"], "required")
	}
	if fe["permission_id"] != "required" {
		t.Fatalf("permission_id=%q want %q", fe["permission_id"], "required")
	}
}
