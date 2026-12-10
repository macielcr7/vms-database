package auth

import (
	"context"
	"testing"
)

func TestCreateSessionUseCase_Execute_requiresUserId(t *testing.T) {
	uc := CreateSessionUseCase{Sessions: fakeSessionRepo{}}
	_, err := uc.Execute(context.Background(), CreateSessionInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
