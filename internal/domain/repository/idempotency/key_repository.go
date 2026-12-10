package idempotency

import (
	"context"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
)

type AcquireResult string

const (
	AcquireResultAcquired          AcquireResult = "acquired"
	AcquireResultAlreadyInProgress AcquireResult = "already_in_progress"
	AcquireResultAlreadyCompleted  AcquireResult = "already_completed"
	AcquireResultHashMismatch      AcquireResult = "hash_mismatch"
)

type AcquireOutput struct {
	Result AcquireResult
	Record domainid.Key
}

type KeyRepository interface {
	Acquire(ctx context.Context, scope, key, requestHash, ownerToken string, ttlSeconds uint32) (AcquireOutput, error)
	Complete(ctx context.Context, scope, key, ownerToken string, responseJSON any) (bool, error)
	Fail(ctx context.Context, scope, key, ownerToken, errorMessage string) (bool, error)
	Release(ctx context.Context, scope, key, ownerToken, errorMessage string) (bool, error)
}
