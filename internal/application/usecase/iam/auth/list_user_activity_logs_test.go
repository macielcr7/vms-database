package auth

import (
	"context"
	"testing"
)

func TestListUserActivityLogsUseCase_Execute_requiresRepo(t *testing.T) {
	uc := ListUserActivityLogsUseCase{}
	_, _, err := uc.Execute(context.Background(), ListUserActivityLogsInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
