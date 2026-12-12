package core

import (
	"context"
	"fmt"

	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const (
	maxHealthDvrPage    = 100
	maxHealthCameraPage = 500
	maxHealthPageBytes  = 128 * 1024
	// Allow for the response flags, maximum uint64 cursor and length prefixes.
	healthResponseEnvelope = 15
	healthItemOverhead     = 11
)

func validateHealthPage(size, maxBytes uint32, maxItems int) error {
	if size == 0 || size > uint32(maxItems) {
		return status.Errorf(codes.InvalidArgument, "page_size must be between 1 and %d", maxItems)
	}
	if maxBytes < healthResponseEnvelope || maxBytes > maxHealthPageBytes {
		return status.Errorf(codes.InvalidArgument, "max_bytes must be between %d and %d", healthResponseEnvelope, maxHealthPageBytes)
	}
	return nil
}

func (h *CoreHandler) ListDvrHealthPage(ctx context.Context, req *corepb.ListDvrHealthPageRequest) (*corepb.ListDvrHealthPageResponse, error) {
	if err := validateHealthPage(req.GetPageSize(), req.GetMaxBytes(), maxHealthDvrPage); err != nil {
		return nil, err
	}
	resp := &corepb.ListDvrHealthPageResponse{}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), 0); err != nil {
		return resp, nil
	}
	repo, ok := h.ucListActiveDvrs.Repo.(portscatalog.DvrHealthPageRepository)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "paged DVR health catalog unavailable")
	}
	items, err := repo.ListActiveHealthPage(ctx, portscatalog.HealthPage{AfterID: req.GetAfterId(), Limit: int(req.GetPageSize()) + 1, CondominiumID: grpcshared.ScopedCondominiumID(req.GetContext())})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	used := healthResponseEnvelope
	for _, item := range items {
		if len(resp.Dvrs) >= int(req.GetPageSize()) {
			resp.HasMore = true
			break
		}
		mapped := grpcshared.MapCoreDvr(item)
		itemSize := proto.Size(mapped) + healthItemOverhead
		if used+itemSize > int(req.GetMaxBytes()) {
			if len(resp.Dvrs) == 0 {
				return nil, status.Error(codes.ResourceExhausted, "one DVR exceeds max_bytes")
			}
			resp.HasMore = true
			break
		}
		used += itemSize
		resp.Dvrs = append(resp.Dvrs, mapped)
	}
	if resp.HasMore {
		resp.NextAfterId = resp.Dvrs[len(resp.Dvrs)-1].GetId()
	}
	return resp, nil
}

func (h *CoreHandler) ListCameraHealthPage(ctx context.Context, req *corepb.ListCameraHealthPageRequest) (*corepb.ListCameraHealthPageResponse, error) {
	if err := validateHealthPage(req.GetPageSize(), req.GetMaxBytes(), maxHealthCameraPage); err != nil {
		return nil, err
	}
	if len(req.GetDvrIds()) == 0 || len(req.GetDvrIds()) > maxHealthDvrPage {
		return nil, status.Error(codes.InvalidArgument, "requests require 1 to 100 dvr_ids")
	}
	seen := make(map[uint64]struct{}, len(req.GetDvrIds()))
	for _, id := range req.GetDvrIds() {
		if id == 0 {
			return nil, status.Error(codes.InvalidArgument, "dvr_ids must be nonzero")
		}
		if _, ok := seen[id]; ok {
			return nil, status.Error(codes.InvalidArgument, "dvr_ids must be unique")
		}
		seen[id] = struct{}{}
	}
	resp := &corepb.ListCameraHealthPageResponse{}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), 0); err != nil {
		return resp, nil
	}
	repo, ok := h.ucListCamerasByDvr.Repo.(portscatalog.CameraHealthPageRepository)
	if !ok {
		return nil, status.Error(codes.Unimplemented, "paged camera health catalog unavailable")
	}
	items, err := repo.ListHealthPage(ctx, req.GetDvrIds(), portscatalog.HealthPage{AfterID: req.GetAfterId(), Limit: int(req.GetPageSize()) + 1, CondominiumID: grpcshared.ScopedCondominiumID(req.GetContext())})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	used := healthResponseEnvelope
	for _, item := range items {
		if len(resp.Cameras) >= int(req.GetPageSize()) {
			resp.HasMore = true
			break
		}
		mapped := grpcshared.MapCoreCamera(item)
		itemSize := proto.Size(mapped) + healthItemOverhead
		if used+itemSize > int(req.GetMaxBytes()) {
			if len(resp.Cameras) == 0 {
				return nil, status.Error(codes.ResourceExhausted, fmt.Sprintf("camera %d exceeds max_bytes", item.ID))
			}
			resp.HasMore = true
			break
		}
		used += itemSize
		resp.Cameras = append(resp.Cameras, mapped)
	}
	if resp.HasMore {
		resp.NextAfterId = resp.Cameras[len(resp.Cameras)-1].GetId()
	}
	return resp, nil
}
