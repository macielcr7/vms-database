package iam

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewRole_DefaultsAndNormalize(t *testing.T) {
	r, err := NewRole(NewRoleParams{Name: "  admin  "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if r.Name != "admin" {
		t.Fatalf("name=%q", r.Name)
	}
	if r.Status != EntityStatusActive {
		t.Fatalf("status=%q want %q", r.Status, EntityStatusActive)
	}
}

func TestNewRole_FieldErrors(t *testing.T) {
	_, err := NewRole(NewRoleParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["name"] != "required" {
		t.Fatalf("name=%q want %q", fe["name"], "required")
	}
}
