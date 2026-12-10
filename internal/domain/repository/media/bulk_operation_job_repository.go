package media

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type BulkOperationJobCreateItemParams struct {
	ResourceKind string
	ResourceID   uint64
}

type BulkOperationJobCreateParams struct {
	OperationKind   string
	ScopeKind       string
	ScopeID         uint64
	CreatedByUserID uint64
	RequestPayload  string
	Items           []BulkOperationJobCreateItemParams
}

type BulkOperationJobListFilter struct {
	OperationKind   string
	ScopeKind       string
	ScopeID         uint64
	Status          string
	CreatedByUserID uint64
	Query           string
}

type BulkOperationJobUpdateParams struct {
	Status         *string
	StatusMessage  *string
	TotalItems     *uint32
	ProcessedItems *uint32
	SucceededItems *uint32
	FailedItems    *uint32
	StartedAt      *time.Time
	CompletedAt    *time.Time
}

type BulkOperationJobItemUpdateParams struct {
	Status        string
	ResultMessage string
	ProcessedAt   *time.Time
}

type BulkOperationJobRepository interface {
	Create(ctx context.Context, p BulkOperationJobCreateParams) (domainmedia.BulkOperationJob, error)
	Get(ctx context.Context, id uint64) (domainmedia.BulkOperationJob, error)
	List(ctx context.Context, filter BulkOperationJobListFilter, p portscommon.Pagination) ([]domainmedia.BulkOperationJob, uint64, error)
	Update(ctx context.Context, id uint64, p BulkOperationJobUpdateParams) (domainmedia.BulkOperationJob, error)
	UpdateItem(ctx context.Context, jobID uint64, resourceKind string, resourceID uint64, p BulkOperationJobItemUpdateParams) (domainmedia.BulkOperationJobItem, error)
}
