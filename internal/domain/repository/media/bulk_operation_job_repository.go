package media

import (
	"context"
	"errors"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

const (
	MaxBulkOperationJobItems         = 20_000
	MaxBulkOperationJobItemPage      = 50
	MaxBulkOperationJobItemBytes     = 65_535 // MySQL TEXT capacity.
	MaxBulkOperationJobProgressItems = 100
	MaxBulkOperationJobProgressBytes = 512 * 1024
)

// ErrBulkOperationJobPageTooLarge indicates that a smaller summary page is required.
var ErrBulkOperationJobPageTooLarge = errors.New("bulk operation job page exceeds the payload budget")

// ErrBulkOperationJobInlineTooLarge indicates that item details must be paginated.
var ErrBulkOperationJobInlineTooLarge = errors.New("inline bulk operation job exceeds the payload budget")

// ErrBulkOperationJobProgressConflict indicates that progress would change an existing result or an invalid job state.
var ErrBulkOperationJobProgressConflict = errors.New("bulk operation job progress conflict")

// BulkOperationJobInlineBudget measures the summary and each item in the caller's response format.
type BulkOperationJobInlineBudget struct {
	MaxBytes     int
	SummaryBytes func(domainmedia.BulkOperationJob) int
	ItemBytes    func(domainmedia.BulkOperationJobItem) int
}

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
	InlineBudget    *BulkOperationJobInlineBudget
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
	InlineBudget   *BulkOperationJobInlineBudget
}

type BulkOperationJobItemUpdateParams struct {
	Status        string
	ResultMessage string
	ProcessedAt   *time.Time
}

// BulkOperationJobItemResult identifies a job item and its terminal outcome.
type BulkOperationJobItemResult struct {
	ResourceKind  string
	ResourceID    uint64
	Status        string
	ResultMessage string
}

// BulkOperationJobCompletion requests completion once every item has a result.
type BulkOperationJobCompletion struct {
	StatusMessage string
	CompletedAt   time.Time
}

// BulkOperationJobProgressParams carries terminal results with a shared processing timestamp.
type BulkOperationJobProgressParams struct {
	Items       []BulkOperationJobItemResult
	ProcessedAt time.Time
	Completion  *BulkOperationJobCompletion
}

type BulkOperationJobRepository interface {
	Create(ctx context.Context, p BulkOperationJobCreateParams) (domainmedia.BulkOperationJob, error)
	Get(ctx context.Context, id uint64, inlineBudget *BulkOperationJobInlineBudget) (domainmedia.BulkOperationJob, error)
	List(ctx context.Context, filter BulkOperationJobListFilter, p portscommon.Pagination) ([]domainmedia.BulkOperationJob, uint64, error)
	ListItems(ctx context.Context, jobID, afterItemID uint64, limit uint32) ([]domainmedia.BulkOperationJobItem, error)
	Update(ctx context.Context, id uint64, p BulkOperationJobUpdateParams) (domainmedia.BulkOperationJob, error)
	UpdateItem(ctx context.Context, jobID uint64, resourceKind string, resourceID uint64, p BulkOperationJobItemUpdateParams) (domainmedia.BulkOperationJobItem, error)
	RecordProgress(ctx context.Context, jobID uint64, p BulkOperationJobProgressParams) (domainmedia.BulkOperationJob, error)
}
