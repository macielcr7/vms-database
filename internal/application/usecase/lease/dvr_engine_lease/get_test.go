package dvrenginelease

import (
	"context"
	"errors"
	"testing"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

func TestGetUseCase_ValidatesInput(t *testing.T) {
	uc := GetUseCase{Repo: fakeLeaseRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetUseCase_Ok(t *testing.T) {
	repo := fakeLeaseRepo{
		getFn: func(_ context.Context, dvrID uint64) (domainlease.DvrEngineLease, error) {
			if dvrID != 11 {
				t.Fatalf("dvr_id=%d want 11", dvrID)
			}
			return domainlease.DvrEngineLease{DvrID: 11, OwnerEngineID: "engine-1"}, nil
		},
	}

	uc := GetUseCase{Repo: repo}
	lease, err := uc.Execute(context.Background(), GetInput{DvrID: 11})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if lease.OwnerEngineID != "engine-1" {
		t.Fatalf("owner_engine_id=%q want engine-1", lease.OwnerEngineID)
	}
}

func TestGetUseCase_BubblesUpNotFound(t *testing.T) {
	repo := fakeLeaseRepo{
		getFn: func(_ context.Context, _ uint64) (domainlease.DvrEngineLease, error) {
			return domainlease.DvrEngineLease{}, portscommon.ErrNotFound
		},
	}

	uc := GetUseCase{Repo: repo}
	_, err := uc.Execute(context.Background(), GetInput{DvrID: 11})
	if !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
