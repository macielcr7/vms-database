package dvrenginelease

import (
	"context"
	"errors"
	"testing"

	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

func TestAcquireOrRenewUseCase_ValidatesInput(t *testing.T) {
	uc := AcquireOrRenewUseCase{Repo: fakeLeaseRepo{}}
	_, err := uc.Execute(context.Background(), AcquireOrRenewInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestAcquireOrRenewUseCase_UsesNormalizedParams(t *testing.T) {
	repo := fakeLeaseRepo{
		acquireFn: func(_ context.Context, p portslease.AcquireOrRenewParams) (portslease.AcquireOrRenewOutput, error) {
			if p.TTLSeconds != 60 {
				t.Fatalf("ttl_seconds=%d want 60", p.TTLSeconds)
			}
			if p.EngineID != "engine-1" {
				t.Fatalf("engine_id=%q want engine-1", p.EngineID)
			}
			if p.OwnerAddr != "host:50052" {
				t.Fatalf("owner_addr=%q want host:50052", p.OwnerAddr)
			}
			return portslease.AcquireOrRenewOutput{Result: portslease.AcquireOrRenewResultAcquired}, nil
		},
	}

	uc := AcquireOrRenewUseCase{Repo: repo}
	_, err := uc.Execute(context.Background(), AcquireOrRenewInput{
		DvrID:     10,
		EngineID:  " engine-1 ",
		OwnerAddr: " host:50052 ",
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
}
