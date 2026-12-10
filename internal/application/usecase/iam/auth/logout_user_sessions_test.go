package auth

import (
	"context"
	"testing"
)

func TestLogoutUserSessionsUseCase_Execute_requiresUserId(t *testing.T) {
	uc := LogoutUserSessionsUseCase{Sessions: fakeSessionRepo{}}
	_, err := uc.Execute(context.Background(), LogoutUserSessionsInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
