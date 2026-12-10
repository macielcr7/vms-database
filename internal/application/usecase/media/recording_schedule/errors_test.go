package recording_schedule

import "testing"

func TestErrInvalidInput_exists(t *testing.T) {
	if ErrInvalidInput == nil {
		t.Fatalf("expected ErrInvalidInput")
	}
}
