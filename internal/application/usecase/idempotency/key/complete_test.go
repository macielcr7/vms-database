package key

import (
	"context"
	"testing"
)

func TestCompleteUseCase_Execute_validatesInput(t *testing.T) {
	uc := CompleteUseCase{Repo: fakeKeyRepo{}}
	_, err := uc.Execute(context.Background(), CompleteInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
