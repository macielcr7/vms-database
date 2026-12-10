package auth

import (
	"context"
	"testing"
)

func TestAuthenticateUserUseCase_Execute_validatesInput(t *testing.T) {
	uc := AuthenticateUserUseCase{Users: fakeUserRepo{}, Hasher: fakeHasher{}}
	_, err := uc.Execute(context.Background(), AuthenticateUserInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
