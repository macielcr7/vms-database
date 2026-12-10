package permission

import (
	"context"
	"testing"
)

func TestDeleteUseCase_Execute_requiresId(t *testing.T) {
	uc := DeleteUseCase{Repo: fakePermissionRepo{}}
	_, err := uc.Execute(context.Background(), DeleteInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
