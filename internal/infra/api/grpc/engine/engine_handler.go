package engine

import (
	"context"

	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	enginepb "github.com/macielcr7/vms-proto-go/gen/database/engine"
	"google.golang.org/grpc"
)

type EngineHandler struct {
	enginepb.UnimplementedVmsDatabaseEngineServiceServer
	core CoreService
}

type CoreService interface {
	ListActiveDvrs(ctx context.Context, req *corepb.ListActiveDvrsRequest) (*corepb.ListActiveDvrsResponse, error)
	GetDvr(ctx context.Context, req *corepb.GetDvrRequest) (*corepb.GetDvrResponse, error)
	GetCamera(ctx context.Context, req *corepb.GetCameraRequest) (*corepb.GetCameraResponse, error)
	ListCamerasByDvr(ctx context.Context, req *corepb.ListCamerasByDvrRequest) (*corepb.ListCamerasByDvrResponse, error)
}

func NewEngineHandler(core CoreService) *EngineHandler {
	return &EngineHandler{core: core}
}

func (h *EngineHandler) Register(s *grpc.Server) {
	enginepb.RegisterVmsDatabaseEngineServiceServer(s, h)
}

func (h *EngineHandler) ListActiveDvrs(ctx context.Context, req *corepb.ListActiveDvrsRequest) (*corepb.ListActiveDvrsResponse, error) {
	return h.core.ListActiveDvrs(ctx, req)
}

func (h *EngineHandler) GetDvr(ctx context.Context, req *corepb.GetDvrRequest) (*corepb.GetDvrResponse, error) {
	return h.core.GetDvr(ctx, req)
}

func (h *EngineHandler) GetCamera(ctx context.Context, req *corepb.GetCameraRequest) (*corepb.GetCameraResponse, error) {
	return h.core.GetCamera(ctx, req)
}

func (h *EngineHandler) ListCamerasByDvr(ctx context.Context, req *corepb.ListCamerasByDvrRequest) (*corepb.ListCamerasByDvrResponse, error) {
	return h.core.ListCamerasByDvr(ctx, req)
}
