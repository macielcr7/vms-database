package bulk_operation_job

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

// RecordProgressUseCase validates a batch of results before opening a transaction.
type RecordProgressUseCase struct {
	Repo portsmedia.BulkOperationJobRepository
}

func (uc RecordProgressUseCase) Execute(ctx context.Context, jobID uint64, params portsmedia.BulkOperationJobProgressParams) (domainmedia.BulkOperationJob, error) {
	if uc.Repo == nil || jobID == 0 {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: repository and job_id are required", ErrInvalidInput)
	}
	if len(params.Items) > portsmedia.MaxBulkOperationJobProgressItems {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: items exceed %d", ErrInvalidInput, portsmedia.MaxBulkOperationJobProgressItems)
	}
	if (len(params.Items) == 0 && params.Completion == nil) || (len(params.Items) > 0 && params.ProcessedAt.IsZero()) {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: items require processed_at, or supply completion", ErrInvalidInput)
	}
	if params.Completion != nil && (params.Completion.CompletedAt.IsZero() || utf8.RuneCountInString(params.Completion.StatusMessage) > 500) {
		return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: completion requires completed_at and at most 500 message characters", ErrInvalidInput)
	}
	type itemKey struct {
		kind string
		id   uint64
	}
	seen := make(map[itemKey]struct{}, len(params.Items))
	payloadBytes := 0
	for _, item := range params.Items {
		if strings.TrimSpace(item.ResourceKind) == "" || utf8.RuneCountInString(item.ResourceKind) > 60 || item.ResourceID == 0 {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: items require resource_kind of at most 60 characters and resource_id", ErrInvalidInput)
		}
		if item.Status != "completed" && item.Status != "failed" {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: item status must be completed or failed", ErrInvalidInput)
		}
		if len(item.ResultMessage) > portsmedia.MaxBulkOperationJobItemBytes {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: result_message exceeds %d bytes", ErrInvalidInput, portsmedia.MaxBulkOperationJobItemBytes)
		}
		payloadBytes += len(item.ResourceKind) + len(item.ResultMessage)
		if payloadBytes > portsmedia.MaxBulkOperationJobProgressBytes {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: item results exceed %d bytes", ErrInvalidInput, portsmedia.MaxBulkOperationJobProgressBytes)
		}
		key := itemKey{kind: item.ResourceKind, id: item.ResourceID}
		if _, duplicate := seen[key]; duplicate {
			return domainmedia.BulkOperationJob{}, fmt.Errorf("%w: duplicate resource %s/%d", ErrInvalidInput, item.ResourceKind, item.ResourceID)
		}
		seen[key] = struct{}{}
	}

	return uc.Repo.RecordProgress(ctx, jobID, params)
}
