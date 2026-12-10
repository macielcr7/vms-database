package key

import (
	"context"
	"testing"
)

func TestFailUseCase_Execute_validatesInput(t *testing.T) {
	uc := FailUseCase{Repo: fakeKeyRepo{}}
	_, err := uc.Execute(context.Background(), FailInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
