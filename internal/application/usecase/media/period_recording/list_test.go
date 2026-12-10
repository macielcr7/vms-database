package period_recording

import (
	"context"
	"testing"
)

func TestListUseCase_Execute_requiresRepo(t *testing.T) {
	_, err := (ListUseCase{}).Execute(context.Background(), ListInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
