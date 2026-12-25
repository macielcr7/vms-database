package catalog

import (
	"context"
	"errors"

	usecasecamera "github.com/macielcr7/vms-database/internal/application/usecase/catalog/camera"
	usecasedvr "github.com/macielcr7/vms-database/internal/application/usecase/catalog/dvr"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *CatalogHandler) ListCameras(ctx context.Context, req *catalogpb.ListCamerasRequest) (*catalogpb.ListCamerasResponse, error) {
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

	statusStr, err := grpcshared.MapCameraStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	var ch *int
	if req.Channel != 0 {
		v := int(req.Channel)
		ch = &v
	}

	out, err := h.ucListCams.Execute(ctx, usecasecamera.ListInput{
		Filter: portscatalog.CameraListFilter{
			DvrID:         req.GetDvrId(),
			CondominiumID: condominiumID,
			Status:        statusStr,
			Channel:       ch,
			Query:         p.Query,
		},
		Pagination: p,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &catalogpb.ListCamerasResponse{
		Meta: &catalogpb.PaginationMeta{
			Page:    uint32(portscommon.NormalizePage(p.Page)),
			PerPage: uint32(portscommon.NormalizePerPage(p.PerPage)),
			Total:   out.Total,
		},
	}
	for _, c := range out.Items {
		resp.Items = append(resp.Items, grpcshared.MapCoreCamera(c))
	}
	return resp, nil
}

func (h *CatalogHandler) CountCameras(ctx context.Context, req *catalogpb.CountCamerasRequest) (*catalogpb.CountCamerasResponse, error) {
	statusStr, err := grpcshared.MapCameraStatusToDB(req.GetStatus())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), req.GetCondominiumId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	var ch *int
	if req.Channel != 0 {
		v := int(req.Channel)
		ch = &v
	}

	total, err := h.ucCountCams.Execute(ctx, usecasecamera.CountInput{
		Filter: portscatalog.CameraListFilter{
			DvrID:         req.GetDvrId(),
			CondominiumID: condominiumID,
			Status:        statusStr,
			Channel:       ch,
			Query:         req.GetQuery(),
		},
	})
	if err != nil {
		if errors.Is(err, usecasecamera.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &catalogpb.CountCamerasResponse{Total: total}, nil
}

func (h *CatalogHandler) CreateCamera(ctx context.Context, req *catalogpb.CreateCameraRequest) (*catalogpb.CreateCameraResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	streamType, err := grpcshared.MapStreamTypeToDB(req.StreamType)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	statusStr, err := grpcshared.MapCameraStatusToDB(req.Status)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	parentDvr, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: req.DvrId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), parentDvr.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	cam, err := h.ucCreateCam.Execute(ctx, usecasecamera.CreateInput{
		DvrID:                   req.DvrId,
		Channel:                 int(req.Channel),
		Name:                    req.Name,
		Description:             req.Description,
		Model:                   req.Model,
		StreamType:              streamType,
		Status:                  statusStr,
		RecordingEnabled:        req.RecordingEnabled,
		StreamingEnabled:        req.StreamingEnabled,
		ContinuousStreamEnabled: req.ContinuousStreamEnabled,
	})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		if errors.Is(err, portscommon.ErrConflict) {
			return nil, status.Error(codes.AlreadyExists, "camera conflict")
		}
		if errors.Is(err, usecasecamera.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &catalogpb.CreateCameraResponse{Camera: grpcshared.MapCoreCamera(cam)}, nil
}

func (h *CatalogHandler) UpdateCamera(ctx context.Context, req *catalogpb.UpdateCameraRequest) (*catalogpb.UpdateCameraResponse, error) {
	if req == nil || req.CameraId == 0 {
		return nil, status.Error(codes.InvalidArgument, "camera_id is required")
	}

	var patch portscatalog.CameraUpdatePatch
	current, err := h.ucGetCam.Execute(ctx, usecasecamera.GetInput{CameraID: req.CameraId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if req.DvrId != nil {
		v := req.GetDvrId()
		targetDvr, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: v})
		if err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "dvr not found")
			}
			return nil, status.Error(codes.Internal, err.Error())
		}
		if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), targetDvr.CondominiumID); err != nil {
			if errors.Is(err, portscommon.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "dvr not found")
			}
			return nil, status.Error(codes.Internal, err.Error())
		}
		patch.DvrID = &v
	}
	if req.Channel != nil {
		v := int(req.GetChannel())
		patch.Channel = &v
	}
	if req.Name != nil {
		patch.Name = req.Name
	}
	if req.Description != nil {
		patch.Description = req.Description
	}
	if req.Model != nil {
		patch.Model = req.Model
	}
	if req.StreamType != nil {
		st, err := grpcshared.MapStreamTypeToDB(req.GetStreamType())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if st != "" {
			patch.StreamType = &st
		}
	}
	if req.Status != nil {
		st, err := grpcshared.MapCameraStatusToDB(req.GetStatus())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		if st != "" {
			patch.Status = &st
		}
	}
	if req.RecordingEnabled != nil {
		v := req.GetRecordingEnabled()
		patch.RecordingEnabled = &v
	}
	if req.StreamingEnabled != nil {
		v := req.GetStreamingEnabled()
		patch.StreamingEnabled = &v
	}
	if req.ContinuousStreamEnabled != nil {
		v := req.GetContinuousStreamEnabled()
		patch.ContinuousStreamEnabled = &v
	}

	cam, err := h.ucUpdateCam.Execute(ctx, usecasecamera.UpdateInput{CameraID: req.CameraId, Patch: patch})
	if err != nil {
		if errors.Is(err, portscommon.ErrForbidden) {
			return nil, status.Error(codes.PermissionDenied, "camera cannot move between condominiums")
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		if errors.Is(err, usecasecamera.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &catalogpb.UpdateCameraResponse{Camera: grpcshared.MapCoreCamera(cam)}, nil
}

func (h *CatalogHandler) DeleteCamera(ctx context.Context, req *catalogpb.DeleteCameraRequest) (*catalogpb.DeleteCameraResponse, error) {
	if req == nil || req.CameraId == 0 {
		return nil, status.Error(codes.InvalidArgument, "camera_id is required")
	}
	current, err := h.ucGetCam.Execute(ctx, usecasecamera.GetInput{CameraID: req.CameraId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), current.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	deleted, err := h.ucDeleteCam.Execute(ctx, usecasecamera.DeleteInput{CameraID: req.CameraId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !deleted {
		return nil, status.Error(codes.NotFound, "camera not found")
	}
	return &catalogpb.DeleteCameraResponse{Deleted: true}, nil
}
