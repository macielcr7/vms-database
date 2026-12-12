package devicehealth

import (
	"context"
	"strings"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type snapshotStoreStub struct {
	legacy, compact int
	items           []domainsystem.DeviceHealthSnapshot
}

func (s *snapshotStoreStub) GetDeviceHealthSnapshots(context.Context, []domainsystem.DeviceHealthSnapshotRef) ([]domainsystem.DeviceHealthSnapshot, error) {
	return nil, nil
}
func (s *snapshotStoreStub) UpsertDeviceHealthSnapshots(_ context.Context, items []domainsystem.DeviceHealthSnapshot) ([]domainsystem.DeviceHealthSnapshot, error) {
	s.legacy++
	s.items = items
	return items, nil
}
func (s *snapshotStoreStub) UpsertDeviceHealthSnapshotsCompact(_ context.Context, items []domainsystem.DeviceHealthSnapshot) error {
	s.compact++
	s.items = items
	return nil
}
func TestUpsertSnapshotsCompactAndLegacy(t *testing.T) {
	store := &snapshotStoreStub{}
	uc := UpsertSnapshotsUseCase{Repo: store}
	items := []domainsystem.DeviceHealthSnapshot{{ResourceType: " DVR ", ResourceID: 1, Name: " DVR ", Status: " ACTIVE ", Source: " CATALOG "}}
	out, err := uc.Execute(context.Background(), UpsertSnapshotsInput{Items: items, Compact: true})
	if err != nil || len(out) != 0 || store.compact != 1 || store.items[0].Name != "DVR" {
		t.Fatalf("compact: out=%v store=%+v err=%v", out, store, err)
	}
	out, err = uc.Execute(context.Background(), UpsertSnapshotsInput{Items: items})
	if err != nil || len(out) != 1 || store.legacy != 1 {
		t.Fatalf("legacy: out=%v store=%+v err=%v", out, store, err)
	}
	items[0].Name = strings.Repeat("x", 151)
	if _, err = uc.Execute(context.Background(), UpsertSnapshotsInput{Items: items, Compact: true}); err == nil || store.compact != 1 {
		t.Fatalf("expected validation error, err=%v", err)
	}
}
