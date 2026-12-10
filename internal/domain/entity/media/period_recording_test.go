package media

import (
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewPeriodRecordingCreate_Normalize(t *testing.T) {
	loc := time.FixedZone("BRT", -3*60*60)
	start := time.Date(2026, time.March, 20, 11, 58, 0, 0, loc)
	end := time.Date(2026, time.March, 20, 12, 4, 0, 0, loc)
	releaseAt := time.Date(2026, time.March, 20, 12, 4, 59, 0, loc)

	p, err := NewPeriodRecordingCreate(PeriodRecordingCreateParams{
		DvrID:     1,
		CameraID:  2,
		StartTime: start,
		EndTime:   end,
		ReleaseAt: releaseAt,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.StartTime.Location() != time.UTC {
		t.Fatalf("start_time location=%v want UTC", p.StartTime.Location())
	}
	if p.EndTime.Location() != time.UTC {
		t.Fatalf("end_time location=%v want UTC", p.EndTime.Location())
	}
	if p.ReleaseAt.Location() != time.UTC {
		t.Fatalf("release_at location=%v want UTC", p.ReleaseAt.Location())
	}
}

func TestNewPeriodRecordingCreate_FieldErrors(t *testing.T) {
	_, err := NewPeriodRecordingCreate(PeriodRecordingCreateParams{})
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
	if fe["start_time"] != "required" {
		t.Fatalf("start_time=%q want %q", fe["start_time"], "required")
	}
	if fe["end_time"] != "required" {
		t.Fatalf("end_time=%q want %q", fe["end_time"], "required")
	}
	if fe["release_at"] != "required" {
		t.Fatalf("release_at=%q want %q", fe["release_at"], "required")
	}
}

func TestPeriodRecordingCreate_ValidateTimeOrdering(t *testing.T) {
	start := time.Date(2026, time.March, 20, 12, 4, 0, 0, time.UTC)
	end := start.Add(-time.Minute)
	releaseAt := end.Add(-time.Second)

	_, err := NewPeriodRecordingCreate(PeriodRecordingCreateParams{
		DvrID:     1,
		CameraID:  2,
		StartTime: start,
		EndTime:   end,
		ReleaseAt: releaseAt,
	})
	if err == nil {
		t.Fatalf("expected error")
	}
	var fe validation.FieldErrors
	if !errors.As(err, &fe) {
		t.Fatalf("expected FieldErrors, got %T: %v", err, err)
	}
	if fe["end_time"] != "must_be_after_start_time" {
		t.Fatalf("end_time=%q", fe["end_time"])
	}
	if fe["release_at"] != "must_be_on_or_after_end_time" {
		t.Fatalf("release_at=%q", fe["release_at"])
	}
}

func TestPeriodRecordingUpdateStatusPatch_NormalizeAndValidate(t *testing.T) {
	status := "  COMPLETED  "
	message := "  pronto  "

	patch := PeriodRecordingUpdateStatusPatch{
		Status:        &status,
		StatusMessage: &message,
	}
	patch.Normalize()
	if *patch.Status != "completed" {
		t.Fatalf("status=%q", *patch.Status)
	}
	if *patch.StatusMessage != "pronto" {
		t.Fatalf("status_message=%q", *patch.StatusMessage)
	}
	if err := patch.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
