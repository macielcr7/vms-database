package media

import (
	"context"
	"errors"

	usecasecamera "github.com/macielcr7/vms-database/internal/application/usecase/catalog/camera"
	usecasedvr "github.com/macielcr7/vms-database/internal/application/usecase/catalog/dvr"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ensureDvrInScope(ctx context.Context, requestCtx *commonpb.RequestContext, dvrID uint64) error {
	item, err := h.ucGetDvr.Execute(ctx, usecasedvr.GetInput{DvrID: dvrID})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return status.Error(codes.NotFound, "dvr not found")
		}
		return status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(requestCtx, item.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return status.Error(codes.NotFound, "dvr not found")
		}
		return status.Error(codes.Internal, err.Error())
	}
	return nil
}

func (h *MediaHandler) ensureCameraInScope(ctx context.Context, requestCtx *commonpb.RequestContext, cameraID uint64) error {
	item, err := h.ucGetCamera.Execute(ctx, usecasecamera.GetInput{CameraID: cameraID})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return status.Error(codes.NotFound, "camera not found")
		}
		return status.Error(codes.Internal, err.Error())
	}
	if err := grpcshared.EnsureCondominiumInScope(requestCtx, item.CondominiumID); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return status.Error(codes.NotFound, "camera not found")
		}
		return status.Error(codes.Internal, err.Error())
	}
	return nil
}
