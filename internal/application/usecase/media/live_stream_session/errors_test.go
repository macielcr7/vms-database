package live_stream_session

import (
	"errors"
	"testing"
)

func TestErrInvalidInput_IsSentinel(t *testing.T) {
	err := errors.Join(ErrInvalidInput, errors.New("camera_id is required"))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput to match joined error")
	}
}
