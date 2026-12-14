package system

import (
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestReportDeviceConnectivityRequiresEngineAndTimestamp(t *testing.T) {
	h := &SystemHandler{}
	for _, tc := range []struct {
		in   *systempb.ReportDeviceConnectivityRequest
		code codes.Code
	}{
		{nil, codes.InvalidArgument},
		{&systempb.ReportDeviceConnectivityRequest{}, codes.InvalidArgument},
		{&systempb.ReportDeviceConnectivityRequest{ObservedAt: &timestamppb.Timestamp{Nanos: -1}}, codes.InvalidArgument},
		{&systempb.ReportDeviceConnectivityRequest{ObservedAt: timestamppb.Now()}, codes.PermissionDenied},
		{&systempb.ReportDeviceConnectivityRequest{ObservedAt: timestamppb.Now(), Context: &commonpb.RequestContext{SourceService: "vms-gateway"}}, codes.PermissionDenied},
		{&systempb.ReportDeviceConnectivityRequest{ObservedAt: timestamppb.Now(), Context: &commonpb.RequestContext{SourceService: "vms-engine", RoleId: 4}}, codes.InvalidArgument},
	} {
		if _, err := h.ReportDeviceConnectivity(t.Context(), tc.in); status.Code(err) != tc.code {
			t.Fatalf("got %v want %s", err, tc.code)
		}
	}
}

func TestDeviceSignalTimeIndependentOfCatalogCapture(t *testing.T) {
	s := domainsystem.DeviceHealthSnapshot{CapturedAt: time.Now().UTC()}
	if deviceHealthSnapshotToProto(s).GetLastSignalAt() != nil {
		t.Fatal("catalog snapshot fabricated evidence")
	}
	at := s.CapturedAt.Add(-4 * time.Minute)
	s.LastSignalAt = &at
	if p := deviceHealthSnapshotToProto(s); !p.GetLastSignalAt().AsTime().Equal(at) || !p.GetCapturedAt().AsTime().Equal(s.CapturedAt) {
		t.Fatal("snapshot capture and evidence timestamps not preserved")
	}
}

func TestReportDeviceVideoQualityRejectsMissingQuality(t *testing.T) {
	h := &SystemHandler{}
	for _, req := range []*systempb.ReportDeviceConnectivityRequest{
		nil,
		{DvrId: 1, ObservedAt: timestamppb.Now(), Context: &commonpb.RequestContext{SourceService: "vms-engine"}},
	} {
		if _, err := h.ReportDeviceVideoQuality(t.Context(), req); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("missing measurement was treated as a positive login: %v", err)
		}
	}
}
