package media

import (
	"errors"
	"time"

	usecasebulkoperationjob "github.com/macielcr7/vms-database/internal/application/usecase/media/bulk_operation_job"
	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var inlineBulkJobResponses = portsmedia.BulkOperationJobInlineBudget{
	MaxBytes: admission.MaxMessageBytes,
	SummaryBytes: func(job domainmedia.BulkOperationJob) int {
		// The response wrapper adds a tag and a length prefix of up to four bytes.
		return proto.Size(toProtoBulkOperationJob(job)) + 5
	},
	ItemBytes: func(item domainmedia.BulkOperationJobItem) int {
		return proto.Size(&mediapb.BulkOperationJob{Items: []*mediapb.BulkOperationJobItem{toProtoBulkOperationJobItem(item)}})
	},
}

func inlineBulkJobBudget(summaryOnly bool) *portsmedia.BulkOperationJobInlineBudget {
	if summaryOnly {
		return nil
	}
	return &inlineBulkJobResponses
}

func toProtoBulkOperationJob(item domainmedia.BulkOperationJob) *mediapb.BulkOperationJob {
	out := &mediapb.BulkOperationJob{
		Id:                 item.ID,
		OperationKind:      item.OperationKind,
		ScopeKind:          item.ScopeKind,
		ScopeId:            item.ScopeID,
		CreatedByUserId:    item.CreatedByUserID,
		Status:             item.Status,
		StatusMessage:      item.StatusMessage,
		RequestPayloadJson: item.RequestPayload,
		TotalItems:         item.TotalItems,
		ProcessedItems:     item.ProcessedItems,
		SucceededItems:     item.SucceededItems,
		FailedItems:        item.FailedItems,
		StartedAt:          grpcshared.ToTimestamp(item.StartedAt),
		CompletedAt:        grpcshared.ToTimestamp(item.CompletedAt),
		CreatedAt:          grpcshared.ToTimestamp(item.CreatedAt),
		UpdatedAt:          grpcshared.ToTimestamp(item.UpdatedAt),
	}
	if len(item.Items) != 0 {
		out.Items = make([]*mediapb.BulkOperationJobItem, 0, len(item.Items))
		for _, current := range item.Items {
			out.Items = append(out.Items, toProtoBulkOperationJobItem(current))
		}
	}
	return out
}

func toProtoBulkOperationJobItem(item domainmedia.BulkOperationJobItem) *mediapb.BulkOperationJobItem {
	return &mediapb.BulkOperationJobItem{
		Id:            item.ID,
		JobId:         item.JobID,
		ResourceKind:  item.ResourceKind,
		ResourceId:    item.ResourceID,
		Status:        item.Status,
		ResultMessage: item.ResultMessage,
		ProcessedAt:   grpcshared.ToTimestamp(item.ProcessedAt),
		CreatedAt:     grpcshared.ToTimestamp(item.CreatedAt),
		UpdatedAt:     grpcshared.ToTimestamp(item.UpdatedAt),
	}
}

func mapBulkOperationJobError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, portscommon.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, portscommon.ErrConflict):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, portsmedia.ErrBulkOperationJobProgressConflict):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, portsmedia.ErrBulkOperationJobPageTooLarge):
		return status.Error(codes.ResourceExhausted, "bulk operation job page exceeds the payload budget; reduce per_page")
	case errors.Is(err, portsmedia.ErrBulkOperationJobInlineTooLarge):
		return status.Error(codes.ResourceExhausted, "inline job exceeds the response budget; use summary_only and ListBulkOperationJobItems")
	case errors.Is(err, usecasebulkoperationjob.ErrInvalidInput):
		return grpcshared.InvalidArgument(err)
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}
