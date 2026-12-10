package lease

import (
	"context"

	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
)

type AcquireOrRenewParams struct {
	DvrID                uint64
	EngineID             string
	InstanceID           string
	OwnerAddr            string
	TTLSeconds           uint32
	ExpectedFencingToken *uint64
}

type AcquireOrRenewResult string

const (
	AcquireOrRenewResultAcquired     AcquireOrRenewResult = "acquired"
	AcquireOrRenewResultRenewed      AcquireOrRenewResult = "renewed"
	AcquireOrRenewResultOwnedByOther AcquireOrRenewResult = "owned_by_other"
	AcquireOrRenewResultFenced       AcquireOrRenewResult = "fenced"
)

type AcquireOrRenewOutput struct {
	Result AcquireOrRenewResult
	Lease  domainlease.DvrEngineLease
}

type ReleaseParams struct {
	DvrID        uint64
	EngineID     string
	InstanceID   string
	FencingToken uint64
}

type ReleaseResult string

const (
	ReleaseResultReleased ReleaseResult = "released"
	ReleaseResultNotFound ReleaseResult = "not_found"
	ReleaseResultNotOwner ReleaseResult = "not_owner"
	ReleaseResultFenced   ReleaseResult = "fenced"
)

type ReleaseOutput struct {
	Result ReleaseResult
	Lease  domainlease.DvrEngineLease
}

type OwnerCount struct {
	OwnerEngineID  string
	OwnerAddr      string
	ActiveDvrCount uint32
}

type DvrEngineLeaseRepository interface {
	AcquireOrRenew(ctx context.Context, p AcquireOrRenewParams) (AcquireOrRenewOutput, error)
	Release(ctx context.Context, p ReleaseParams) (ReleaseOutput, error)
	Get(ctx context.Context, dvrID uint64) (domainlease.DvrEngineLease, error)
	CountActiveByOwner(ctx context.Context) ([]OwnerCount, error)
}
