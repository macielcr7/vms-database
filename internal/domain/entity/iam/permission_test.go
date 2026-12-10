package iam

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewPermission_DefaultsAndNormalize(t *testing.T) {
	p, err := NewPermission(NewPermissionParams{Permission: "  dvrs.read  "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Permission != "dvrs.read" {
		t.Fatalf("permission=%q", p.Permission)
	}
	if p.Status != EntityStatusActive {
		t.Fatalf("status=%q want %q", p.Status, EntityStatusActive)
	}
}

func TestNewPermission_FieldErrors(t *testing.T) {
	_, err := NewPermission(NewPermissionParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["permission"] != "required" {
		t.Fatalf("permission=%q want %q", fe["permission"], "required")
	}
}
