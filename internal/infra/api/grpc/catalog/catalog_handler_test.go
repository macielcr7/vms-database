package catalog

import (
	"testing"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCatalogHandler_CreateDvr_Validations(t *testing.T) {
	h := NewCatalogHandler(nil, nil, nil)

	_, err := h.CreateDvr(nil, nil)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}

	_, err = h.CreateDvr(nil, &catalogpb.CreateDvrRequest{Name: "x", Manufacturer: "dahua", Username: "u"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestCatalogHandler_ListDvrs_InvalidStatus(t *testing.T) {
	h := NewCatalogHandler(nil, nil, nil)
	_, err := h.ListDvrs(nil, &catalogpb.ListDvrsRequest{
		Status: commonpb.DvrStatus(999),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestCatalogHandler_CreateCamera_InvalidStreamType(t *testing.T) {
	h := NewCatalogHandler(nil, nil, nil)
	_, err := h.CreateCamera(nil, &catalogpb.CreateCameraRequest{
		DvrId:      1,
		Name:       "cam",
		StreamType: commonpb.StreamType(999),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}
}
