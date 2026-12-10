package lease

import (
	"context"
	"testing"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
)

type fakeDvrEngineLeaseRepository struct{}

func (fakeDvrEngineLeaseRepository) AcquireOrRenew(context.Context, AcquireOrRenewParams) (AcquireOrRenewOutput, error) {
	return AcquireOrRenewOutput{}, nil
}

func (fakeDvrEngineLeaseRepository) Release(context.Context, ReleaseParams) (ReleaseOutput, error) {
	return ReleaseOutput{}, nil
}

func (fakeDvrEngineLeaseRepository) Get(context.Context, uint64) (domainlease.DvrEngineLease, error) {
	return domainlease.DvrEngineLease{}, nil
}

func (fakeDvrEngineLeaseRepository) CountActiveByOwner(context.Context) ([]OwnerCount, error) {
	return nil, nil
}

func TestDvrEngineLeaseRepository_Contract(t *testing.T) {
	var repo DvrEngineLeaseRepository = fakeDvrEngineLeaseRepository{}
	if repo == nil {
		t.Fatalf("expected repository implementation")
	}
}
