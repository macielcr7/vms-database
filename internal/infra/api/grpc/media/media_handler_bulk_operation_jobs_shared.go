package media

import (
	"errors"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func toProtoBulkOperationJob(item domainmedia.BulkOperationJob, includeItems bool) *mediapb.BulkOperationJob {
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
	if includeItems {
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
