package auth

import (
	"context"
	"testing"
)

func TestRotateSessionRefreshTokenUseCase_Execute_requiresSessionId(t *testing.T) {
	uc := RotateSessionRefreshTokenUseCase{Sessions: fakeSessionRepo{}}
	_, err := uc.Execute(context.Background(), RotateSessionRefreshTokenInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
