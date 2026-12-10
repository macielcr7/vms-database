package dvrenginelease

import (
	"context"
	"errors"
	"testing"

	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

func TestReleaseUseCase_ValidatesInput(t *testing.T) {
	uc := ReleaseUseCase{Repo: fakeLeaseRepo{}}
	_, err := uc.Execute(context.Background(), ReleaseInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestReleaseUseCase_UsesRepo(t *testing.T) {
	repo := fakeLeaseRepo{
		releaseFn: func(_ context.Context, p portslease.ReleaseParams) (portslease.ReleaseOutput, error) {
			if p.DvrID != 20 {
				t.Fatalf("dvr_id=%d want 20", p.DvrID)
			}
			if p.EngineID != "engine-2" {
				t.Fatalf("engine_id=%q want engine-2", p.EngineID)
			}
			if p.FencingToken != 7 {
				t.Fatalf("fencing_token=%d want 7", p.FencingToken)
			}
			return portslease.ReleaseOutput{Result: portslease.ReleaseResultReleased}, nil
		},
	}

	uc := ReleaseUseCase{Repo: repo}
	_, err := uc.Execute(context.Background(), ReleaseInput{
		DvrID:        20,
		EngineID:     "engine-2",
		FencingToken: 7,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
}
