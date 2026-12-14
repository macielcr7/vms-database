package idempotency

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	usecasekey "github.com/macielcr7/vms-database/internal/application/usecase/idempotency/key"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	idempotencypb "github.com/macielcr7/vms-proto-go/gen/database/idempotency"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type IdempotencyHandler struct {
	idempotencypb.UnimplementedVmsDatabaseIdempotencyServiceServer
	ucAcquire  usecasekey.AcquireUseCase
	ucBegin    usecasekey.BeginExecutionUseCase
	ucComplete usecasekey.CompleteUseCase
	ucFail     usecasekey.FailUseCase
	ucRelease  usecasekey.ReleaseUseCase
}

func NewIdempotencyHandler(repo portsid.KeyRepository) *IdempotencyHandler {
	return &IdempotencyHandler{
		ucAcquire:  usecasekey.AcquireUseCase{Repo: repo},
		ucBegin:    usecasekey.BeginExecutionUseCase{Repo: repo},
		ucComplete: usecasekey.CompleteUseCase{Repo: repo},
		ucFail:     usecasekey.FailUseCase{Repo: repo},
		ucRelease:  usecasekey.ReleaseUseCase{Repo: repo},
	}
}

func (h *IdempotencyHandler) Register(s *grpc.Server) {
	idempotencypb.RegisterVmsDatabaseIdempotencyServiceServer(s, h)
}

func (h *IdempotencyHandler) AcquireIdempotencyKey(ctx context.Context, req *idempotencypb.AcquireIdempotencyKeyRequest) (*idempotencypb.AcquireIdempotencyKeyResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucAcquire.Execute(ctx, usecasekey.AcquireInput{
		Scope:       req.Scope,
		Key:         req.IdempotencyKey,
		RequestHash: req.RequestHash,
		OwnerToken:  ownershipToken(req.GetContext()),
		TTLSeconds:  req.TtlSeconds,
	})
	if err != nil {
		if errors.Is(err, usecasekey.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &idempotencypb.AcquireIdempotencyKeyResponse{
		Status: mapAcquireStatus(out.Result),
		Record: &idempotencypb.IdempotencyKeyRecord{
			Scope:          out.Record.Scope,
			IdempotencyKey: out.Record.Key,
			RequestHash:    out.Record.RequestHash,
			Status:         out.Record.Status,
			ExpiresAt:      grpcshared.ToTimestamp(out.Record.ExpiresAt),
			CreatedAt:      grpcshared.ToTimestamp(out.Record.CreatedAt),
		},
	}

	if resp.Status == idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED && len(out.Record.ResponseJSON) > 0 {
		var m map[string]any
		if err := json.Unmarshal(out.Record.ResponseJSON, &m); err == nil {
			if st, err := structpb.NewStruct(m); err == nil {
				resp.CachedResponse = st
			}
		}
	}

	return resp, nil
}

func (h *IdempotencyHandler) BeginIdempotencyExecution(ctx context.Context, req *idempotencypb.BeginIdempotencyExecutionRequest) (*idempotencypb.BeginIdempotencyExecutionResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	started, err := h.ucBegin.Execute(ctx, req.GetScope(), req.GetIdempotencyKey(), ownershipToken(req.GetContext()))
	if err != nil {
		if errors.Is(err, usecasekey.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !started {
		return nil, status.Error(codes.FailedPrecondition, "idempotency key cannot start execution")
	}
	return &idempotencypb.BeginIdempotencyExecutionResponse{}, nil
}

func (h *IdempotencyHandler) CompleteIdempotencyKey(ctx context.Context, req *idempotencypb.CompleteIdempotencyKeyRequest) (*idempotencypb.CompleteIdempotencyKeyResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	updated, err := h.ucComplete.Execute(ctx, usecasekey.CompleteInput{
		Scope:          req.Scope,
		Key:            req.IdempotencyKey,
		OwnerToken:     ownershipToken(req.GetContext()),
		ResponseJSON:   req.ResponseJson.AsMap(),
		OutcomeUnknown: req.GetOutcomeUnknown(),
	})
	if err != nil {
		if errors.Is(err, usecasekey.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "idempotency key not found")
	}
	return &idempotencypb.CompleteIdempotencyKeyResponse{Updated: true}, nil
}

func (h *IdempotencyHandler) FailIdempotencyKey(ctx context.Context, req *idempotencypb.FailIdempotencyKeyRequest) (*idempotencypb.FailIdempotencyKeyResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	updated, err := h.ucFail.Execute(ctx, usecasekey.FailInput{
		Scope:        req.Scope,
		Key:          req.IdempotencyKey,
		OwnerToken:   ownershipToken(req.GetContext()),
		ErrorMessage: req.ErrorMessage,
	})
	if err != nil {
		if errors.Is(err, usecasekey.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "idempotency key not found")
	}
	return &idempotencypb.FailIdempotencyKeyResponse{Updated: true}, nil
}

func (h *IdempotencyHandler) ReleaseIdempotencyKey(ctx context.Context, req *idempotencypb.ReleaseIdempotencyKeyRequest) (*idempotencypb.ReleaseIdempotencyKeyResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	updated, err := h.ucRelease.Execute(ctx, usecasekey.ReleaseInput{
		Scope:        req.Scope,
		Key:          req.IdempotencyKey,
		OwnerToken:   ownershipToken(req.GetContext()),
		ErrorMessage: req.ErrorMessage,
	})
	if err != nil {
		if errors.Is(err, usecasekey.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !updated {
		return nil, status.Error(codes.NotFound, "idempotency key not found")
	}
	return &idempotencypb.ReleaseIdempotencyKeyResponse{Updated: true}, nil
}

func mapAcquireStatus(r portsid.AcquireResult) idempotencypb.AcquireStatus {
	switch r {
	case portsid.AcquireResultAcquired:
		return idempotencypb.AcquireStatus_ACQUIRE_STATUS_ACQUIRED
	case portsid.AcquireResultAlreadyInProgress:
		return idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_IN_PROGRESS
	case portsid.AcquireResultAlreadyCompleted:
		return idempotencypb.AcquireStatus_ACQUIRE_STATUS_ALREADY_COMPLETED
	case portsid.AcquireResultOutcomeUnknown:
		return idempotencypb.AcquireStatus_ACQUIRE_STATUS_OUTCOME_UNKNOWN
	case portsid.AcquireResultHashMismatch:
		return idempotencypb.AcquireStatus_ACQUIRE_STATUS_HASH_MISMATCH
	default:
		return idempotencypb.AcquireStatus_ACQUIRE_STATUS_UNSPECIFIED
	}
}

func ownershipToken(ctx *commonpb.RequestContext) string {
	if ctx == nil {
		return ""
	}
	if requestID := strings.TrimSpace(ctx.GetRequestId()); requestID != "" {
		return requestID
	}
	return strings.TrimSpace(ctx.GetCorrelationId())
}
