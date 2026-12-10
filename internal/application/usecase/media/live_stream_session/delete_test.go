package live_stream_session

import (
	"context"
	"errors"
	"testing"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

func TestDeleteUseCase_ValidatesInput(t *testing.T) {
	uc := DeleteUseCase{Repo: fakeRepo{}}
	_, err := uc.Execute(context.Background(), DeleteInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestDeleteUseCase_DelegatesToRepo(t *testing.T) {
	uc := DeleteUseCase{
		Repo: fakeRepo{
			deleteFn: func(_ context.Context, sessionID uint64) (portsmedia.DeleteLiveStreamSessionOutput, error) {
				if sessionID != 77 {
					t.Fatalf("sessionID=%d", sessionID)
				}
				return portsmedia.DeleteLiveStreamSessionOutput{Deleted: true}, nil
			},
		},
	}

	out, err := uc.Execute(context.Background(), DeleteInput{SessionID: 77})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !out.Deleted {
		t.Fatalf("expected Deleted=true")
	}
}
