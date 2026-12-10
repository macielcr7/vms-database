package key

import (
	"context"
	"testing"
)

func TestReleaseUseCase_ExecuteValidatesInput(t *testing.T) {
	uc := ReleaseUseCase{Repo: fakeKeyRepo{}}
	_, err := uc.Execute(context.Background(), ReleaseInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
