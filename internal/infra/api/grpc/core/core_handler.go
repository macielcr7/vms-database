package core

import (
	"context"
	"errors"

	usecasecamera "github.com/macielcr7/vms-database/internal/application/usecase/catalog/camera"
	usecasedvr "github.com/macielcr7/vms-database/internal/application/usecase/catalog/dvr"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CoreHandler struct {
	corepb.UnimplementedVmsDatabaseCoreServiceServer
	ucListActiveDvrs   usecasedvr.ListActiveUseCase
	ucGetDvr           usecasedvr.GetUseCase
	ucGetCamera        usecasecamera.GetUseCase
	ucListCamerasByDvr usecasecamera.ListByDvrUseCase
}

func NewCoreHandler(dvrsRepo portscatalog.DvrReadRepository, camerasRepo portscatalog.CameraReadRepository) *CoreHandler {
	return &CoreHandler{
		ucListActiveDvrs:   usecasedvr.ListActiveUseCase{Repo: dvrsRepo},
		ucGetDvr:           usecasedvr.GetUseCase{Repo: dvrsRepo},
		ucGetCamera:        usecasecamera.GetUseCase{Repo: camerasRepo},
		ucListCamerasByDvr: usecasecamera.ListByDvrUseCase{Repo: camerasRepo},
	}
}

func (h *CoreHandler) Register(s *grpc.Server) {
	corepb.RegisterVmsDatabaseCoreServiceServer(s, h)
}

func (h *CoreHandler) ListActiveDvrs(ctx context.Context, req *corepb.ListActiveDvrsRequest) (*corepb.ListActiveDvrsResponse, error) {
	dvrs, err := h.ucListActiveDvrs.Execute(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &corepb.ListActiveDvrsResponse{}
	for _, d := range dvrs {
		if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), d.CondominiumID); err != nil {
			continue
		}
		if req != nil && !req.IncludeCredentials {
			d.Password = ""
		}
		resp.Dvrs = append(resp.Dvrs, grpcshared.MapCoreDvr(d))
	}
	return resp, nil
}

func (h *CoreHandler) GetDvr(ctx context.Context, req *corepb.GetDvrRequest) (*corepb.GetDvrResponse, error) {
	if req == nil || req.DvrId == 0 {
		return nil, status.Error(codes.InvalidArgument, "dvr_id is required")
	}

	d, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: req.DvrId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), d.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !req.IncludeCredentials {
		d.Password = ""
	}
	return &corepb.GetDvrResponse{Dvr: grpcshared.MapCoreDvr(d)}, nil
}

func (h *CoreHandler) GetCamera(ctx context.Context, req *corepb.GetCameraRequest) (*corepb.GetCameraResponse, error) {
	if req == nil || req.CameraId == 0 {
		return nil, status.Error(codes.InvalidArgument, "camera_id is required")
	}

	cam, err := h.ucGetCamera.Execute(ctx, usecasecamera.GetInput{CameraID: req.CameraId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), cam.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "camera not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &corepb.GetCameraResponse{Camera: grpcshared.MapCoreCamera(cam)}, nil
}

func (h *CoreHandler) ListCamerasByDvr(ctx context.Context, req *corepb.ListCamerasByDvrRequest) (*corepb.ListCamerasByDvrResponse, error) {
	if req == nil || req.DvrId == 0 {
		return nil, status.Error(codes.InvalidArgument, "dvr_id is required")
	}

	dvr, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: req.DvrId})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), dvr.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "dvr not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	cameras, err := h.ucListCamerasByDvr.Execute(ctx, usecasecamera.ListByDvrInput{DvrID: req.DvrId})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	resp := &corepb.ListCamerasByDvrResponse{}
	for _, c := range cameras {
		if err := grpcshared.EnsureCondominiumInScope(req.GetContext(), c.CondominiumID); err != nil {
			continue
		}
		resp.Cameras = append(resp.Cameras, grpcshared.MapCoreCamera(c))
	}
	return resp, nil
}
