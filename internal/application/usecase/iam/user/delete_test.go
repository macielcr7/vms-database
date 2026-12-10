package user

import (
	"context"
	"testing"
)

func TestDeleteUseCase_Execute_requiresId(t *testing.T) {
	uc := DeleteUseCase{Repo: fakeUserRepo{}}
	_, err := uc.Execute(context.Background(), DeleteInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
