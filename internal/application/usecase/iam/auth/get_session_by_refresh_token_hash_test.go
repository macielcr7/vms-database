package auth

import (
	"context"
	"testing"
)

func TestGetSessionByRefreshTokenHashUseCase_Execute_requiresHash(t *testing.T) {
	uc := GetSessionByRefreshTokenHashUseCase{Sessions: fakeSessionRepo{}, Clock: fakeClock{}}
	_, err := uc.Execute(context.Background(), GetSessionByRefreshTokenHashInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
