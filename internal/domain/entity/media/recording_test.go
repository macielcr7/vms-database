package media

import (
	"errors"
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewRecordingCreate_DefaultsAndNormalize(t *testing.T) {
	p, err := NewRecordingCreate(RecordingCreateParams{
		DvrID:         1,
		CameraID:      2,
		RecordingType: "",
		FileName:      "  a.dav ",
		FilePath:      "  p/a.dav ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.RecordingType != "manual" {
		t.Fatalf("recording_type=%q want %q", p.RecordingType, "manual")
	}
	if p.FileName != "a.dav" {
		t.Fatalf("file_name=%q", p.FileName)
	}
	if p.FilePath != "p/a.dav" {
		t.Fatalf("file_path=%q", p.FilePath)
	}
}

func TestNewRecordingCreate_FieldErrors(t *testing.T) {
	_, err := NewRecordingCreate(RecordingCreateParams{})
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

func TestNewRecordingCreate_AllowsEmptyFileFields(t *testing.T) {
	p, err := NewRecordingCreate(RecordingCreateParams{
		DvrID:    1,
		CameraID: 2,
		FileName: "",
		FilePath: "",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.FileName != "" || p.FilePath != "" {
		t.Fatalf("file fields should be empty: file_name=%q file_path=%q", p.FileName, p.FilePath)
	}
}
