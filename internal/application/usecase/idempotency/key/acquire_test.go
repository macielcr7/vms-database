package key

import (
	"context"
	"testing"
)

func TestAcquireUseCase_Execute_validatesInput(t *testing.T) {
	uc := AcquireUseCase{Repo: fakeKeyRepo{}}
	_, err := uc.Execute(context.Background(), AcquireInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
