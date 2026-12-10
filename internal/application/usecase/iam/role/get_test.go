package role

import (
	"context"
	"testing"
)

func TestGetUseCase_Execute_requiresId(t *testing.T) {
	uc := GetUseCase{Repo: fakeRoleRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
