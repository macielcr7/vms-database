package permission

import (
	"context"
	"testing"
)

func TestGetUseCase_Execute_requiresId(t *testing.T) {
	uc := GetUseCase{Repo: fakePermissionRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
