package media

import (
	"errors"
	"testing"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/validation"
)

func TestNewLiveStreamSessionCreate_Normalize(t *testing.T) {
	expiresAt := time.Date(2026, 3, 9, 10, 0, 0, 0, time.FixedZone("BRT", -3*60*60))

	p, err := NewLiveStreamSessionCreate(LiveStreamSessionCreateParams{
		DvrID:     1,
		CameraID:  2,
		StreamID:  "  camera-1  ",
		ExpiresAt: expiresAt,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if p.StreamID != "camera-1" {
		t.Fatalf("stream_id=%q want %q", p.StreamID, "camera-1")
	}
	if !p.ExpiresAt.Equal(expiresAt.UTC()) {
		t.Fatalf("expires_at=%v want %v", p.ExpiresAt, expiresAt.UTC())
	}
}

func TestNewLiveStreamSessionCreate_FieldErrors(t *testing.T) {
	_, err := NewLiveStreamSessionCreate(LiveStreamSessionCreateParams{})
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
	if fe["expires_at"] != "required" {
		t.Fatalf("expires_at=%q want %q", fe["expires_at"], "required")
	}
}

func TestNewLiveStreamSessionRenew_Normalize(t *testing.T) {
	streamID := "  stream-a  "
	expiresAt := time.Date(2026, 3, 9, 11, 0, 0, 0, time.FixedZone("BRT", -3*60*60))

	p, err := NewLiveStreamSessionRenew(LiveStreamSessionRenewParams{
		StreamID:  &streamID,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if p.StreamID == nil || *p.StreamID != "stream-a" {
		t.Fatalf("stream_id=%v want %q", p.StreamID, "stream-a")
	}
	if !p.ExpiresAt.Equal(expiresAt.UTC()) {
		t.Fatalf("expires_at=%v want %v", p.ExpiresAt, expiresAt.UTC())
	}
}
