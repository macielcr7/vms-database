package dvrenginelease

import (
	"errors"
	"testing"
)

func TestErrInvalidInput_IsSentinel(t *testing.T) {
	err := errors.Join(ErrInvalidInput, errors.New("repo is required"))
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput to match joined error")
	}
}
