package media

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewReplaySessionCreate_Normalize(t *testing.T) {
	p, err := NewReplaySessionCreate(ReplaySessionCreateParams{
		DvrID:    1,
		CameraID: 2,
		FileName: "  f.dav ",
		FilePath: "  p/f.dav ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.FileName != "f.dav" {
		t.Fatalf("file_name=%q", p.FileName)
	}
	if p.FilePath != "p/f.dav" {
		t.Fatalf("file_path=%q", p.FilePath)
	}
}

func TestNewReplaySessionCreate_FieldErrors(t *testing.T) {
	_, err := NewReplaySessionCreate(ReplaySessionCreateParams{})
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
	if fe["camera_id"] != "required" {
		t.Fatalf("camera_id=%q want %q", fe["camera_id"], "required")
	}
}
