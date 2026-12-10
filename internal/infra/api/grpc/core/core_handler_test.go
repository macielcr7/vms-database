package core

import (
	"testing"

	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCoreHandler_Validations(t *testing.T) {
	h := NewCoreHandler(nil, nil)

	_, err := h.GetDvr(nil, nil)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}
	_, err = h.GetDvr(nil, &corepb.GetDvrRequest{DvrId: 0})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}

	_, err = h.GetCamera(nil, &corepb.GetCameraRequest{CameraId: 0})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}

	_, err = h.ListCamerasByDvr(nil, &corepb.ListCamerasByDvrRequest{DvrId: 0})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}
}
