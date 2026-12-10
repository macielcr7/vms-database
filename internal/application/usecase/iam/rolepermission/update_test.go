package rolepermission

import (
	"context"
	"testing"
)

func TestUpdateUseCase_Execute_requiresId(t *testing.T) {
	uc := UpdateUseCase{Repo: fakeRolePermissionRepo{}}
	_, err := uc.Execute(context.Background(), UpdateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
