package system

import (
	"context"
	"strings"
	"testing"

	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type compactExecutorStub struct {
	input usecasedevicehealth.UpsertSnapshotsInput
}

func (s *compactExecutorStub) Execute(_ context.Context, input usecasedevicehealth.UpsertSnapshotsInput) ([]domainsystem.DeviceHealthSnapshot, error) {
	s.input = input
	return []domainsystem.DeviceHealthSnapshot{{ID: 99}}, nil
}
func TestCompactSnapshotHandlerAcknowledgesWithoutRows(t *testing.T) {
	exec := &compactExecutorStub{}
	h := &SystemHandler{ucUpsertDeviceHealthSnapshots: exec}
	req := &systempb.UpsertSystemDeviceHealthSnapshotsRequest{Compact: true, Items: []*systempb.SystemDeviceHealthSnapshotInput{{ResourceType: "dvr", ResourceId: 1, Name: "DVR", Status: "active", Source: "catalog"}}}
	resp, err := h.UpsertSystemDeviceHealthSnapshots(context.Background(), req)
	if err != nil || !resp.GetCompact() || len(resp.GetItems()) != 0 || !exec.input.Compact {
		t.Fatalf("response=%v input=%+v err=%v", resp, exec.input, err)
	}
	req.Items[0].Name = strings.Repeat("x", 128*1024)
	if _, err = h.UpsertSystemDeviceHealthSnapshots(context.Background(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("oversize code=%v", status.Code(err))
	}
	req.Compact = false
	req.Items[0].Name = "DVR"
	resp, err = h.UpsertSystemDeviceHealthSnapshots(context.Background(), req)
	if err != nil || resp.GetCompact() || len(resp.GetItems()) != 1 {
		t.Fatalf("legacy response=%v err=%v", resp, err)
	}
}
