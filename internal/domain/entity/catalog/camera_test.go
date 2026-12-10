package catalog

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewCamera_DefaultsAndNormalize(t *testing.T) {
	c, err := NewCamera(NewCameraParams{
		DvrID:       1,
		Name:        " cam ",
		StreamType:  "",
		Status:      "",
		Description: "  d  ",
		Model:       "  m  ",
		Channel:     0,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Name != "cam" {
		t.Fatalf("name=%q", c.Name)
	}
	if c.Description != "d" {
		t.Fatalf("description=%q", c.Description)
	}
	if c.Model != "m" {
		t.Fatalf("model=%q", c.Model)
	}
	if c.StreamType != "main" {
		t.Fatalf("stream_type=%q want %q", c.StreamType, "main")
	}
	if c.Status != "active" {
		t.Fatalf("status=%q want %q", c.Status, "active")
	}
}

func TestNewCamera_FieldErrors(t *testing.T) {
	_, err := NewCamera(NewCameraParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["dvr_id"] != "required" {
		t.Fatalf("dvr_id=%q want %q", fe["dvr_id"], "required")
	}
	if fe["name"] != "required" {
		t.Fatalf("name=%q want %q", fe["name"], "required")
	}
}

func TestNewCamera_InvalidStreamType(t *testing.T) {
	_, err := NewCamera(NewCameraParams{DvrID: 1, Name: "n", StreamType: "weird"})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["stream_type"] != "in" {
		t.Fatalf("stream_type=%q want %q", fe["stream_type"], "in")
	}
}
