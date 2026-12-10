package dvrenginelease

import (
	"context"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
)

type fakeLeaseRepo struct {
	acquireFn            func(context.Context, portslease.AcquireOrRenewParams) (portslease.AcquireOrRenewOutput, error)
	releaseFn            func(context.Context, portslease.ReleaseParams) (portslease.ReleaseOutput, error)
	getFn                func(context.Context, uint64) (domainlease.DvrEngineLease, error)
	countActiveByOwnerFn func(context.Context) ([]portslease.OwnerCount, error)
}

func (f fakeLeaseRepo) AcquireOrRenew(ctx context.Context, p portslease.AcquireOrRenewParams) (portslease.AcquireOrRenewOutput, error) {
	if f.acquireFn == nil {
		return portslease.AcquireOrRenewOutput{}, nil
	}
	return f.acquireFn(ctx, p)
}

func (f fakeLeaseRepo) Release(ctx context.Context, p portslease.ReleaseParams) (portslease.ReleaseOutput, error) {
	if f.releaseFn == nil {
		return portslease.ReleaseOutput{}, nil
	}
	return f.releaseFn(ctx, p)
}

func (f fakeLeaseRepo) Get(ctx context.Context, dvrID uint64) (domainlease.DvrEngineLease, error) {
	if f.getFn == nil {
		return domainlease.DvrEngineLease{}, nil
	}
	return f.getFn(ctx, dvrID)
}

func (f fakeLeaseRepo) CountActiveByOwner(ctx context.Context) ([]portslease.OwnerCount, error) {
	if f.countActiveByOwnerFn == nil {
		return nil, nil
	}
	return f.countActiveByOwnerFn(ctx)
}
