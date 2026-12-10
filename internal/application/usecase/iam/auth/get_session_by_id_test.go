package auth

import (
	"context"
	"testing"
)

func TestGetSessionByIDUseCase_Execute_requiresSessionID(t *testing.T) {
	uc := GetSessionByIDUseCase{Sessions: fakeSessionRepo{}, Clock: fakeClock{}}
	_, err := uc.Execute(context.Background(), GetSessionByIDInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
