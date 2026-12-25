package catalog

import (
	"context"
	"errors"

	usecasedvr "github.com/macielcr7/vms-database/internal/application/usecase/catalog/dvr"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *CatalogHandler) ListDvrs(ctx context.Context, req *catalogpb.ListDvrsRequest) (*catalogpb.ListDvrsResponse, error) {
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

	statusStr, err := grpcshared.MapDvrStatusToDB(commonpb.DvrStatus(req.GetStatus()))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	out, err := h.ucListDvrs.Execute(ctx, usecasedvr.ListInput{
		Filter: portscatalog.DvrListFilter{
			CondominiumID: condominiumID,
			Status:        statusStr,
			Manufacturer:  req.GetManufacturer(),
			Query:         p.Query,
		},
		Pagination: p,
	})
	if err != nil {
		if errors.Is(err, usecasedvr.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &catalogpb.ListDvrsResponse{
		Meta: &catalogpb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, d := range out.Items {
		if req != nil && !req.IncludeCredentials {
			d.Password = ""
		}
		resp.Items = append(resp.Items, grpcshared.MapCoreDvr(d))
	}
	return resp, nil
}

func (h *CatalogHandler) CountDvrs(ctx context.Context, req *catalogpb.CountDvrsRequest) (*catalogpb.CountDvrsResponse, error) {
	statusStr, err := grpcshared.MapDvrStatusToDB(commonpb.DvrStatus(req.GetStatus()))
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	total, err := h.ucCountDvrs.Execute(ctx, usecasedvr.CountInput{
		Filter: portscatalog.DvrListFilter{
			CondominiumID: condominiumID,
			Status:        statusStr,
			Manufacturer:  req.GetManufacturer(),
			Query:         req.GetQuery(),
		},
	})
	if err != nil {
		if errors.Is(err, usecasedvr.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.CountDvrsResponse{Total: total}, nil
}

func (h *CatalogHandler) CreateDvr(ctx context.Context, req *catalogpb.CreateDvrRequest) (*catalogpb.CreateDvrResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	statusStr, err := grpcshared.MapDvrStatusToDB(req.Status)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	d, err := h.ucCreateDvr.Execute(ctx, usecasedvr.CreateInput{
		Name:            req.Name,
		Description:     req.Description,
		CondominiumID:   condominiumID,
		IPAddress:       req.IpAddress,
		Port:            int(req.Port),
		Username:        req.Username,
		Password:        req.Password,
		Manufacturer:    req.Manufacturer,
		Model:           req.Model,
		FirmwareVersion: req.FirmwareVersion,
		SerialNumber:    req.SerialNumber,
		Status:          statusStr,
		MaxChannels:     int(req.MaxChannels),
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "dvr already exists")
		}
		if errors.Is(err, usecasedvr.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.CreateDvrResponse{Dvr: grpcshared.MapCoreDvr(d)}, nil
}

func (h *CatalogHandler) UpdateDvr(ctx context.Context, req *catalogpb.UpdateDvrRequest) (*catalogpb.UpdateDvrResponse, error) {
	if req == nil || req.DvrId == 0 {
		return nil, status.Error(codes.InvalidArgument, "dvr_id is required")
	}

	var patch portscatalog.DvrUpdatePatch
	current, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: req.DvrId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	rc := req.GetContext()
	if rc.GetCondominiumId() != 0 && current.CondominiumID == 0 {
		return nil, status.Error(codes.NotFound, "dvr not found")
	}
	patch.ExpectedCondominiumID = &current.CondominiumID
	if req.CondominiumId != nil && (req.GetClearCondominium() || req.GetCondominiumId() == 0) {
		return nil, status.Error(codes.InvalidArgument, "use either a positive condominium_id or clear_condominium")
	}
	if req.GetClearCondominium() || req.CondominiumId != nil && req.GetCondominiumId() != current.CondominiumID {
		if rc.GetSourceService() != "vms-gateway" || rc.GetUserId() == 0 || rc.GetRoleId() == 0 || rc.GetCondominiumId() != 0 {
			return nil, status.Error(codes.PermissionDenied, "global administrator required")
		}
		patch.TransferUserID = rc.UserId
		patch.TransferRoleID = rc.RoleId
		patch.ClearCondominium = req.GetClearCondominium()
	}
	if req.Name != nil {
		patch.Name = req.Name
	}
	if req.Description != nil {
		patch.Description = req.Description
	}
	if req.CondominiumId != nil {
		condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		patch.CondominiumID = &condominiumID
	}
	if req.IpAddress != nil {
		patch.IPAddress = req.IpAddress
	}
	if req.Port != nil {
		v := int(req.GetPort())
		patch.Port = &v
	}
	if req.Username != nil {
		patch.Username = req.Username
	}
	if req.Password != nil {
		patch.Password = req.Password
	}
	if req.Manufacturer != nil {
		patch.Manufacturer = req.Manufacturer
	}
	if req.Model != nil {
		patch.Model = req.Model
	}
	if req.FirmwareVersion != nil {
		patch.FirmwareVersion = req.FirmwareVersion
	}
	if req.SerialNumber != nil {
		patch.SerialNumber = req.SerialNumber
	}
	if req.Status != nil {
		statusStr, err := grpcshared.MapDvrStatusToDB(req.GetStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if statusStr != "" {
			patch.Status = &statusStr
		}
	}
	if req.MaxChannels != nil {
		v := int(req.GetMaxChannels())
		patch.MaxChannels = &v
	}

	d, err := h.ucUpdateDvr.Execute(ctx, usecasedvr.UpdateInput{DvrID: req.DvrId, Patch: patch})
	if err != nil {
		if errors.Is(err, portscatalog.ErrDvrInUse) {
			return nil, status.Error(codes.FailedPrecondition, portscatalog.ErrDvrInUse.Error())
		}
		if errors.Is(err, portscatalog.ErrCondominiumUnavailable) {
			return nil, status.Error(codes.InvalidArgument, "condominium unavailable")
		}
		if errors.Is(err, portscommon.ErrForbidden) {
			return nil, status.Error(codes.PermissionDenied, "global administrator required")
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "conflict")
		}
		if errors.Is(err, usecasedvr.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &catalogpb.UpdateDvrResponse{Dvr: grpcshared.MapCoreDvr(d)}, nil
}

func (h *CatalogHandler) DeleteDvr(ctx context.Context, req *catalogpb.DeleteDvrRequest) (*catalogpb.DeleteDvrResponse, error) {
	if req == nil || req.DvrId == 0 {
		return nil, status.Error(codes.InvalidArgument, "dvr_id is required")
	}
	current, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: req.DvrId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	deleted, err := h.ucDeleteDvr.Execute(ctx, usecasedvr.DeleteInput{DvrID: req.DvrId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "dvr not found")
	}
	return &catalogpb.DeleteDvrResponse{Deleted: true}, nil
}
