package catalog

import (
	"context"
	"errors"
	"strings"

	usecasecondominium "github.com/macielcr7/vms-database/internal/application/usecase/catalog/condominium"
	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mapCondominiumStatusToDB(s catalogpb.CondominiumStatus) (string, error) {
	switch s {
	case catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_UNSPECIFIED:
		return "", nil
	case catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_ACTIVE:
		return "active", nil
	case catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_INACTIVE:
		return "inactive", nil
	default:
		return "", errors.New("invalid condominium status")
	}
}

func mapCondominiumStatusFromDB(s string) catalogpb.CondominiumStatus {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "active":
		return catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_ACTIVE
	case "inactive":
		return catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_INACTIVE
	default:
		return catalogpb.CondominiumStatus_CONDOMINIUM_STATUS_UNSPECIFIED
	}
}

func toPBCondominium(item domaincatalog.Condominium) *catalogpb.Condominium {
	return &catalogpb.Condominium{
		Id:        item.ID,
		Name:      item.Name,
		Address:   item.Address,
		Status:    mapCondominiumStatusFromDB(item.Status),
		CreatedAt: grpcshared.ToTimestamp(item.CreatedAt),
		UpdatedAt: grpcshared.ToTimestamp(item.UpdatedAt),
	}
}

func (h *CatalogHandler) ListCondominiums(ctx context.Context, req *catalogpb.ListCondominiumsRequest) (*catalogpb.ListCondominiumsResponse, error) {
	var p portscommon.Pagination
	if req != nil && req.Pagination != nil {
		p = portscommon.Pagination{
			Page:    int(req.Pagination.Page),
			PerPage: int(req.Pagination.PerPage),
			Sort:    req.Pagination.Sort,
			Order:   req.Pagination.Order,
			Query:   req.Pagination.Query,
		}
	}

	statusStr, err := mapCondominiumStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	out, err := h.ucListCondominiums.Execute(ctx, usecasecondominium.ListInput{
		Filter: portscatalog.CondominiumListFilter{
			Status: statusStr,
			Query:  p.Query,
		},
		Pagination: p,
	})
	if err != nil {
		if errors.Is(err, usecasecondominium.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &catalogpb.ListCondominiumsResponse{
		Meta: &catalogpb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, toPBCondominium(item))
	}
	return resp, nil
}

func (h *CatalogHandler) CountCondominiums(ctx context.Context, req *catalogpb.CountCondominiumsRequest) (*catalogpb.CountCondominiumsResponse, error) {
	statusStr, err := mapCondominiumStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	total, err := h.ucCountCondominiums.Execute(ctx, usecasecondominium.CountInput{
		Filter: portscatalog.CondominiumListFilter{
			Status: statusStr,
			Query:  req.GetQuery(),
		},
	})
	if err != nil {
		if errors.Is(err, usecasecondominium.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.CountCondominiumsResponse{Total: total}, nil
}

func (h *CatalogHandler) GetCondominium(ctx context.Context, req *catalogpb.GetCondominiumRequest) (*catalogpb.GetCondominiumResponse, error) {
	if req == nil || req.GetCondominiumId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "condominium_id is required")
	}

	item, err := h.ucGetCondominium.Execute(ctx, usecasecondominium.GetInput{CondominiumID: req.GetCondominiumId()})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "condominium not found")
		}
		if errors.Is(err, usecasecondominium.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.GetCondominiumResponse{
		Condominium: toPBCondominium(item),
	}, nil
}

func (h *CatalogHandler) CreateCondominium(ctx context.Context, req *catalogpb.CreateCondominiumRequest) (*catalogpb.CreateCondominiumResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := mapCondominiumStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	item, err := h.ucCreateCondominium.Execute(ctx, usecasecondominium.CreateInput{
		Name:    req.GetName(),
		Address: req.GetAddress(),
		Status:  statusStr,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "condominium already exists")
		}
		if errors.Is(err, usecasecondominium.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.CreateCondominiumResponse{
		Condominium: toPBCondominium(item),
	}, nil
}

func (h *CatalogHandler) UpdateCondominium(ctx context.Context, req *catalogpb.UpdateCondominiumRequest) (*catalogpb.UpdateCondominiumResponse, error) {
	if req == nil || req.GetCondominiumId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "condominium_id is required")
	}

	var patch domaincatalog.CondominiumUpdatePatch
	if req.Name != nil {
		patch.Name = req.Name
	}
	if req.Address != nil {
		patch.Address = req.Address
	}
	if req.Status != nil {
		statusStr, err := mapCondominiumStatusToDB(req.GetStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if statusStr != "" {
			patch.Status = &statusStr
		}
	}

	item, err := h.ucUpdateCondominium.Execute(ctx, usecasecondominium.UpdateInput{
		CondominiumID: req.GetCondominiumId(),
		Patch:         patch,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "condominium not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "conflict")
		}
		if errors.Is(err, usecasecondominium.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.UpdateCondominiumResponse{
		Condominium: toPBCondominium(item),
	}, nil
}

func (h *CatalogHandler) DeleteCondominium(ctx context.Context, req *catalogpb.DeleteCondominiumRequest) (*catalogpb.DeleteCondominiumResponse, error) {
	if req == nil || req.GetCondominiumId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "condominium_id is required")
	}

	deleted, err := h.ucDeleteCondominium.Execute(ctx, usecasecondominium.DeleteInput{CondominiumID: req.GetCondominiumId()})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "condominium not found")
	}
	return &catalogpb.DeleteCondominiumResponse{Deleted: true}, nil
}
