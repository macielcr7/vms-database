package user

import (
	"context"
	"testing"
)

func TestCreateUseCase_Execute_validatesInput(t *testing.T) {
	uc := CreateUseCase{Repo: fakeUserRepo{}, Hasher: fakeHasher{}}
	_, err := uc.Execute(context.Background(), CreateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
