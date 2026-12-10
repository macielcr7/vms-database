package rolepermission

import (
	"context"
	"testing"
)

func TestDeleteUseCase_Execute_requiresId(t *testing.T) {
	uc := DeleteUseCase{Repo: fakeRolePermissionRepo{}}
	_, err := uc.Execute(context.Background(), DeleteInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
