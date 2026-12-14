package key

import (
	"context"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
)

type fakeKeyRepo struct{}

func (fakeKeyRepo) Acquire(ctx context.Context, scope, key, requestHash, ownerToken string, ttlSeconds uint32) (portsid.AcquireOutput, error) {
	return portsid.AcquireOutput{Result: portsid.AcquireResultAcquired, Record: domainid.Key{Scope: scope, Key: key}}, nil
}
func (fakeKeyRepo) BeginExecution(ctx context.Context, scope, key, ownerToken string) (bool, error) {
	return true, nil
}
func (fakeKeyRepo) Complete(ctx context.Context, scope, key, ownerToken string, responseJSON any, outcomeUnknown bool) (bool, error) {
	return true, nil
}
func (fakeKeyRepo) Fail(ctx context.Context, scope, key, ownerToken, errorMessage string) (bool, error) {
	return true, nil
}
func (fakeKeyRepo) Release(ctx context.Context, scope, key, ownerToken, errorMessage string) (bool, error) {
	return true, nil
}
