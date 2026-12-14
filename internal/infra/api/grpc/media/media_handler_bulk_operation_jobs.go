package media

import (
	"context"

	usecasebulkoperationjob "github.com/macielcr7/vms-database/internal/application/usecase/media/bulk_operation_job"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const maxBulkJobRequestPayloadBytes = 1024 * 1024

func (h *MediaHandler) CreateBulkOperationJob(ctx context.Context, req *mediapb.CreateBulkOperationJobRequest) (*mediapb.CreateBulkOperationJobResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(req.GetItems()) > portsmedia.MaxBulkOperationJobItems {
		return nil, status.Errorf(codes.InvalidArgument, "items exceed %d", portsmedia.MaxBulkOperationJobItems)
	}
	if len(req.GetRequestPayloadJson()) > maxBulkJobRequestPayloadBytes {
		return nil, status.Errorf(codes.InvalidArgument, "request_payload_json exceeds %d bytes", maxBulkJobRequestPayloadBytes)
	}
	items := make([]portsmedia.BulkOperationJobCreateItemParams, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		items = append(items, portsmedia.BulkOperationJobCreateItemParams{
			ResourceKind: item.GetResourceKind(),
			ResourceID:   item.GetResourceId(),
		})
	}
	out, err := h.ucCreateBulkJob.Execute(ctx, usecasebulkoperationjob.CreateInput{
		Params: portsmedia.BulkOperationJobCreateParams{
			OperationKind:   req.GetOperationKind(),
			ScopeKind:       req.GetScopeKind(),
			ScopeID:         req.GetScopeId(),
			CreatedByUserID: req.GetCreatedByUserId(),
			RequestPayload:  req.GetRequestPayloadJson(),
			Items:           items,
			InlineBudget:    inlineBulkJobBudget(req.GetSummaryOnly()),
		},
	})
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	return &mediapb.CreateBulkOperationJobResponse{Job: toProtoBulkOperationJob(out)}, nil
}

func (h *MediaHandler) GetBulkOperationJob(ctx context.Context, req *mediapb.GetBulkOperationJobRequest) (*mediapb.GetBulkOperationJobResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	out, err := h.ucGetBulkJob.Execute(ctx, usecasebulkoperationjob.GetInput{
		ID:           req.GetJobId(),
		InlineBudget: inlineBulkJobBudget(req.GetSummaryOnly()),
	})
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	return &mediapb.GetBulkOperationJobResponse{Job: toProtoBulkOperationJob(out)}, nil
}

func (h *MediaHandler) ListBulkOperationJobItems(ctx context.Context, req *mediapb.ListBulkOperationJobItemsRequest) (*mediapb.ListBulkOperationJobItemsResponse, error) {
	out, err := h.ucListBulkJobItems.Execute(ctx, usecasebulkoperationjob.ListItemsInput{
		JobID:       req.GetJobId(),
		AfterItemID: req.GetAfterItemId(),
		Limit:       req.GetLimit(),
	})
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	items := make([]*mediapb.BulkOperationJobItem, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, toProtoBulkOperationJobItem(item))
	}
	return &mediapb.ListBulkOperationJobItemsResponse{Items: items, NextAfterItemId: out.NextAfterItemID}, nil
}

func (h *MediaHandler) ListBulkOperationJobs(ctx context.Context, req *mediapb.ListBulkOperationJobsRequest) (*mediapb.ListBulkOperationJobsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	out, err := h.ucListBulkJobs.Execute(ctx, usecasebulkoperationjob.ListInput{
		Filter: portsmedia.BulkOperationJobListFilter{
			OperationKind:   req.GetOperationKind(),
			ScopeKind:       req.GetScopeKind(),
			ScopeID:         req.GetScopeId(),
			Status:          req.GetStatus(),
			CreatedByUserID: req.GetCreatedByUserId(),
			Query:           req.GetQuery(),
		},
		Pagination: portscommon.Pagination{
			Page:    int(req.GetPage()),
			PerPage: int(req.GetPerPage()),
			Sort:    req.GetSort(),
			Order:   req.GetOrder(),
			Query:   req.GetQuery(),
		},
	})
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	items := make([]*mediapb.BulkOperationJob, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, toProtoBulkOperationJob(item))
	}
	return &mediapb.ListBulkOperationJobsResponse{
		Items:   items,
		Page:    req.GetPage(),
		PerPage: req.GetPerPage(),
		Total:   out.Total,
	}, nil
}

func (h *MediaHandler) UpdateBulkOperationJob(ctx context.Context, req *mediapb.UpdateBulkOperationJobRequest) (*mediapb.UpdateBulkOperationJobResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	out, err := h.ucUpdateBulkJob.Execute(ctx, usecasebulkoperationjob.UpdateInput{
		ID: req.GetJobId(),
		Params: portsmedia.BulkOperationJobUpdateParams{
			Status:         req.Status,
			StatusMessage:  req.StatusMessage,
			TotalItems:     req.TotalItems,
			ProcessedItems: req.ProcessedItems,
			SucceededItems: req.SucceededItems,
			FailedItems:    req.FailedItems,
			StartedAt:      timePtr(grpcshared.FromTimestamp(req.GetStartedAt())),
			CompletedAt:    timePtr(grpcshared.FromTimestamp(req.GetCompletedAt())),
			InlineBudget:   inlineBulkJobBudget(req.GetSummaryOnly()),
		},
	})
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	return &mediapb.UpdateBulkOperationJobResponse{Job: toProtoBulkOperationJob(out)}, nil
}

func (h *MediaHandler) UpdateBulkOperationJobItem(ctx context.Context, req *mediapb.UpdateBulkOperationJobItemRequest) (*mediapb.UpdateBulkOperationJobItemResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(req.GetResultMessage()) > portsmedia.MaxBulkOperationJobItemBytes {
		return nil, status.Errorf(codes.InvalidArgument, "result_message exceeds %d bytes", portsmedia.MaxBulkOperationJobItemBytes)
	}
	out, err := h.ucUpdateBulkJobItem.Execute(ctx, usecasebulkoperationjob.UpdateItemInput{
		JobID:        req.GetJobId(),
		ResourceKind: req.GetResourceKind(),
		ResourceID:   req.GetResourceId(),
		Params: portsmedia.BulkOperationJobItemUpdateParams{
			Status:        req.GetStatus(),
			ResultMessage: req.GetResultMessage(),
			ProcessedAt:   timePtr(grpcshared.FromTimestamp(req.GetProcessedAt())),
		},
	})
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	return &mediapb.UpdateBulkOperationJobItemResponse{Item: toProtoBulkOperationJobItem(out)}, nil
}

func (h *MediaHandler) RecordBulkOperationJobProgress(ctx context.Context, req *mediapb.RecordBulkOperationJobProgressRequest) (*mediapb.RecordBulkOperationJobProgressResponse, error) {
	if req == nil || len(req.GetItems()) > portsmedia.MaxBulkOperationJobProgressItems || proto.Size(req) > portsmedia.MaxBulkOperationJobProgressBytes {
		return nil, status.Errorf(codes.InvalidArgument, "progress requires at most %d items and %d bytes", portsmedia.MaxBulkOperationJobProgressItems, portsmedia.MaxBulkOperationJobProgressBytes)
	}
	params := portsmedia.BulkOperationJobProgressParams{
		Items: make([]portsmedia.BulkOperationJobItemResult, 0, len(req.GetItems())),
	}
	if ts := req.GetProcessedAt(); ts != nil {
		if err := ts.CheckValid(); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid processed_at")
		}
		params.ProcessedAt = grpcshared.FromTimestamp(ts)
	}
	for _, item := range req.GetItems() {
		params.Items = append(params.Items, portsmedia.BulkOperationJobItemResult{
			ResourceKind:  item.GetResourceKind(),
			ResourceID:    item.GetResourceId(),
			Status:        item.GetStatus(),
			ResultMessage: item.GetResultMessage(),
		})
	}
	if completion := req.GetCompletion(); completion != nil {
		ts := completion.GetCompletedAt()
		if err := ts.CheckValid(); err != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid completed_at")
		}
		params.Completion = &portsmedia.BulkOperationJobCompletion{
			StatusMessage: completion.GetStatusMessage(),
			CompletedAt:   grpcshared.FromTimestamp(ts),
		}
	}
	out, err := h.ucRecordJobProgress.Execute(ctx, req.GetJobId(), params)
	if err != nil {
		return nil, mapBulkOperationJobError(err)
	}
	return &mediapb.RecordBulkOperationJobProgressResponse{Job: toProtoBulkOperationJob(out)}, nil
}
