package lease

import (
	"context"
	"errors"
	"time"

	usecaselease "github.com/macielcr7/vms-database/internal/application/usecase/lease/dvr_engine_lease"
	domainlease "github.com/macielcr7/vms-database/internal/domain/entity/lease"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type LeaseHandler struct {
	leasepb.UnimplementedVmsDatabaseLeaseServiceServer
	ucAcquireOrRenew usecaselease.AcquireOrRenewUseCase
	ucRelease        usecaselease.ReleaseUseCase
	ucGet            usecaselease.GetUseCase
	ucCountActive    usecaselease.CountActiveByOwnerUseCase
}

func NewLeaseHandler(repo portslease.DvrEngineLeaseRepository) *LeaseHandler {
	return &LeaseHandler{
		ucAcquireOrRenew: usecaselease.AcquireOrRenewUseCase{Repo: repo},
		ucRelease:        usecaselease.ReleaseUseCase{Repo: repo},
		ucGet:            usecaselease.GetUseCase{Repo: repo},
		ucCountActive:    usecaselease.CountActiveByOwnerUseCase{Repo: repo},
	}
}

func (h *LeaseHandler) Register(s *grpc.Server) {
	leasepb.RegisterVmsDatabaseLeaseServiceServer(s, h)
}

func (h *LeaseHandler) AcquireOrRenewDvrLease(ctx context.Context, req *leasepb.AcquireOrRenewDvrLeaseRequest) (*leasepb.AcquireOrRenewDvrLeaseResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	var expected *uint64
	if req.ExpectedFencingToken != nil {
		value := req.GetExpectedFencingToken()
		expected = &value
	}

	out, err := h.ucAcquireOrRenew.Execute(ctx, usecaselease.AcquireOrRenewInput{
		DvrID:                req.GetDvrId(),
		EngineID:             req.GetEngineId(),
		InstanceID:           req.GetInstanceId(),
		OwnerAddr:            req.GetOwnerAddr(),
		TTLSeconds:           req.GetTtlSeconds(),
		ExpectedFencingToken: expected,
	})
	if err != nil {
		if errors.Is(err, usecaselease.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &leasepb.AcquireOrRenewDvrLeaseResponse{
		Status: mapAcquireOrRenewStatus(out.Result),
		Lease:  mapLease(out.Lease),
	}, nil
}

func (h *LeaseHandler) ReleaseDvrLease(ctx context.Context, req *leasepb.ReleaseDvrLeaseRequest) (*leasepb.ReleaseDvrLeaseResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucRelease.Execute(ctx, usecaselease.ReleaseInput{
		DvrID:        req.GetDvrId(),
		EngineID:     req.GetEngineId(),
		InstanceID:   req.GetInstanceId(),
		FencingToken: req.GetFencingToken(),
	})
	if err != nil {
		if errors.Is(err, usecaselease.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &leasepb.ReleaseDvrLeaseResponse{
		Status: mapReleaseStatus(out.Result),
		Lease:  mapLease(out.Lease),
	}, nil
}

func (h *LeaseHandler) GetDvrLease(ctx context.Context, req *leasepb.GetDvrLeaseRequest) (*leasepb.GetDvrLeaseResponse, error) {
	if req == nil || req.GetDvrId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "dvr_id is required")
	}

	item, err := h.ucGet.Execute(ctx, usecaselease.GetInput{DvrID: req.GetDvrId()})
	if err != nil {
		if errors.Is(err, usecaselease.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "lease not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &leasepb.GetDvrLeaseResponse{Lease: mapLease(item)}, nil
}

func (h *LeaseHandler) CountActiveDvrLeasesByOwner(ctx context.Context, _ *leasepb.CountActiveDvrLeasesByOwnerRequest) (*leasepb.CountActiveDvrLeasesByOwnerResponse, error) {
	items, err := h.ucCountActive.Execute(ctx)
	if err != nil {
		if errors.Is(err, usecaselease.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &leasepb.CountActiveDvrLeasesByOwnerResponse{
		Counts: make([]*leasepb.DvrEngineLeaseOwnerCount, 0, len(items)),
	}
	for _, item := range items {
		resp.Counts = append(resp.Counts, &leasepb.DvrEngineLeaseOwnerCount{
			OwnerEngineId:  item.OwnerEngineID,
			OwnerAddr:      item.OwnerAddr,
			ActiveDvrCount: item.ActiveDvrCount,
		})
	}
	return resp, nil
}

func mapLease(item domainlease.DvrEngineLease) *leasepb.DvrEngineLease {
	if item.DvrID == 0 {
		return nil
	}
	ttl := item.LeaseExpiresAt.Sub(item.ObservedAt)
	expired := ttl <= 0
	var remaining uint32
	if !expired {
		remaining = uint32((ttl + time.Second - time.Nanosecond) / time.Second)
	}

	return &leasepb.DvrEngineLease{
		DvrId:               item.DvrID,
		OwnerEngineId:       item.OwnerEngineID,
		OwnerInstanceId:     item.OwnerInstanceID,
		OwnerAddr:           item.OwnerAddr,
		LeaseExpiresAt:      grpcshared.ToTimestamp(item.LeaseExpiresAt),
		FencingToken:        item.FencingToken,
		LastRenewedAt:       grpcshared.ToTimestamp(item.LastRenewedAt),
		CreatedAt:           grpcshared.ToTimestamp(item.CreatedAt),
		UpdatedAt:           grpcshared.ToTimestamp(item.UpdatedAt),
		RemainingTtlSeconds: remaining,
		Expired:             expired,
	}
}

func mapAcquireOrRenewStatus(result portslease.AcquireOrRenewResult) leasepb.AcquireOrRenewDvrLeaseStatus {
	switch result {
	case portslease.AcquireOrRenewResultAcquired:
		return leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_ACQUIRED
	case portslease.AcquireOrRenewResultRenewed:
		return leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_RENEWED
	case portslease.AcquireOrRenewResultOwnedByOther:
		return leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_OWNED_BY_OTHER
	case portslease.AcquireOrRenewResultFenced:
		return leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_FENCED
	default:
		return leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_UNSPECIFIED
	}
}

func mapReleaseStatus(result portslease.ReleaseResult) leasepb.ReleaseDvrLeaseStatus {
	switch result {
	case portslease.ReleaseResultReleased:
		return leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_RELEASED
	case portslease.ReleaseResultNotFound:
		return leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_NOT_FOUND
	case portslease.ReleaseResultNotOwner:
		return leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_NOT_OWNER
	case portslease.ReleaseResultFenced:
		return leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_FENCED
	default:
		return leasepb.ReleaseDvrLeaseStatus_RELEASE_DVR_LEASE_STATUS_UNSPECIFIED
	}
}
