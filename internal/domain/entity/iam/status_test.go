package iam

import "testing"

func TestEntityStatusConstants(t *testing.T) {
	if EntityStatusActive != "active" {
		t.Fatalf("EntityStatusActive=%q, want %q", EntityStatusActive, "active")
	}
	if EntityStatusInactive != "inactive" {
		t.Fatalf("EntityStatusInactive=%q, want %q", EntityStatusInactive, "inactive")
	}
}
