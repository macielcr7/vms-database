package dvrenginelease

import (
	"context"
	"testing"

	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

func TestCountActiveByOwnerUseCase_ValidatesRepo(t *testing.T) {
	uc := CountActiveByOwnerUseCase{}
	_, err := uc.Execute(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCountActiveByOwnerUseCase_UsesRepo(t *testing.T) {
	repo := fakeLeaseRepo{
		countActiveByOwnerFn: func(context.Context) ([]portslease.OwnerCount, error) {
			return []portslease.OwnerCount{{OwnerEngineID: "engine-a", ActiveDvrCount: 3}}, nil
		},
	}

	uc := CountActiveByOwnerUseCase{Repo: repo}
	out, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if len(out) != 1 || out[0].OwnerEngineID != "engine-a" || out[0].ActiveDvrCount != 3 {
		t.Fatalf("unexpected output=%+v", out)
	}
}
