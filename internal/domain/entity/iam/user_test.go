package iam

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewUser_DefaultsAndNormalize(t *testing.T) {
	u, err := NewUser(NewUserParams{
		Username: "  john  ",
		Email:    "  john@example.com ",
		Password: "x",
		FullName: " John Doe ",
		RoleID:   1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if u.Username != "john" {
		t.Fatalf("username=%q", u.Username)
	}
	if u.Email != "john@example.com" {
		t.Fatalf("email=%q", u.Email)
	}
	if u.FullName != "John Doe" {
		t.Fatalf("full_name=%q", u.FullName)
	}
	if u.Status != EntityStatusActive {
		t.Fatalf("status=%q want %q", u.Status, EntityStatusActive)
	}
}

func TestNewUser_FieldErrors(t *testing.T) {
	_, err := NewUser(NewUserParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["username"] != "required" {
		t.Fatalf("username=%q want %q", fe["username"], "required")
	}
	if fe["email"] != "required" {
		t.Fatalf("email=%q want %q", fe["email"], "required")
	}
	if fe["password"] != "required" {
		t.Fatalf("password=%q want %q", fe["password"], "required")
	}
	if fe["full_name"] != "required" {
		t.Fatalf("full_name=%q want %q", fe["full_name"], "required")
	}
	if fe["role_id"] != "required" {
		t.Fatalf("role_id=%q want %q", fe["role_id"], "required")
	}
}
