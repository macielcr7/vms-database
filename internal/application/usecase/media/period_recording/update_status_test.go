package period_recording

import (
	"context"
	"testing"
)

func TestUpdateStatusUseCase_Execute_requiresID(t *testing.T) {
	uc := UpdateStatusUseCase{Repo: fakePeriodRecordingRepo{}}
	_, err := uc.Execute(context.Background(), UpdateStatusInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
