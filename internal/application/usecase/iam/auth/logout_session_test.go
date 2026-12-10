package auth

import (
	"context"
	"testing"
)

func TestLogoutSessionUseCase_Execute_requiresSessionID(t *testing.T) {
	uc := LogoutSessionUseCase{Sessions: fakeSessionRepo{}}
	_, err := uc.Execute(context.Background(), LogoutSessionInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
