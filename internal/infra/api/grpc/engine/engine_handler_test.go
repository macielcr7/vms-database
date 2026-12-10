package engine

import (
	"context"
	"testing"

	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	"google.golang.org/grpc"
)

type fakeCoreService struct{}

func (fakeCoreService) ListActiveDvrs(ctx context.Context, req *corepb.ListActiveDvrsRequest) (*corepb.ListActiveDvrsResponse, error) {
	return nil, nil
}
func (fakeCoreService) GetDvr(ctx context.Context, req *corepb.GetDvrRequest) (*corepb.GetDvrResponse, error) {
	return nil, nil
}
func (fakeCoreService) GetCamera(ctx context.Context, req *corepb.GetCameraRequest) (*corepb.GetCameraResponse, error) {
	return nil, nil
}
func (fakeCoreService) ListCamerasByDvr(ctx context.Context, req *corepb.ListCamerasByDvrRequest) (*corepb.ListCamerasByDvrResponse, error) {
	return nil, nil
}

func TestEngineHandler_NewAndRegister(t *testing.T) {
	core := fakeCoreService{}
	h := NewEngineHandler(core)
	if h == nil || h.core != core {
		t.Fatalf("engine handler not initialized correctly")
	}

	s := grpc.NewServer()
	h.Register(s)
}
