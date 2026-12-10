package period_recording

import (
	"context"
	"testing"
)

func TestGetUseCase_Execute_requiresID(t *testing.T) {
	uc := GetUseCase{Repo: fakePeriodRecordingRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
