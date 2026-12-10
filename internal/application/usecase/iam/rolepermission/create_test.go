package rolepermission

import (
	"context"
	"testing"
)

func TestCreateUseCase_Execute_validatesInput(t *testing.T) {
	uc := CreateUseCase{Repo: fakeRolePermissionRepo{}}
	_, err := uc.Execute(context.Background(), CreateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
