package devicehealth

import (
	"context"
	"errors"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type storageRecorder struct {
	calls   int
	in      portssystem.DeviceStorageReport
	changes portssystem.StorageAlertChanges
	err     error
}

func (r *storageRecorder) ReportDeviceStorage(_ context.Context, in portssystem.DeviceStorageReport) (portssystem.StorageAlertChanges, error) {
	r.calls++
	r.in = in
	return r.changes, r.err
}

func TestReportStorageValidatesBeforeWriting(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	repo := &storageRecorder{}
	uc := ReportStorageUseCase{Repo: repo, Now: func() time.Time { return now }}
	valid := portssystem.DeviceStorageReport{
		DvrID: 7, CondominiumID: 12,
		Storage: domainsystem.DeviceStorage{
			State: domainsystem.StorageDegraded, DiskCount: 256, FailedDisks: 1, ObservedAt: now.Add(-90 * time.Second),
		},
		Channels: []domainsystem.StorageChannel{{Channel: 0, Recording: true}, {Channel: 65535, Expected: true}},
	}
	for _, tc := range []struct {
		name string
		edit func(*portssystem.DeviceStorageReport)
	}{
		{"missing DVR", func(in *portssystem.DeviceStorageReport) { in.DvrID = 0 }},
		{"unrecognized state", func(in *portssystem.DeviceStorageReport) { in.Storage.State = "normal" }},
		{"too many disks", func(in *portssystem.DeviceStorageReport) { in.Storage.DiskCount = 257 }},
		{"too many failed disks", func(in *portssystem.DeviceStorageReport) { in.Storage.FailedDisks = 257 }},
		{"healthy with failed disk", func(in *portssystem.DeviceStorageReport) { in.Storage.State = domainsystem.StorageHealthy }},
		{"unavailable without failed disks", func(in *portssystem.DeviceStorageReport) {
			in.Storage.State, in.Storage.FailedDisks = domainsystem.StorageUnavailable, 0
		}},
		{"unavailable without disks", func(in *portssystem.DeviceStorageReport) {
			in.Storage.State, in.Storage.DiskCount, in.Storage.FailedDisks = domainsystem.StorageUnavailable, 0, 0
		}},
		{"missing with disks", func(in *portssystem.DeviceStorageReport) { in.Storage.State = domainsystem.StorageMissing }},
		{"old", func(in *portssystem.DeviceStorageReport) {
			in.Storage.ObservedAt = now.Add(-90*time.Second - time.Nanosecond)
		}},
		{"future", func(in *portssystem.DeviceStorageReport) { in.Storage.ObservedAt = now.Add(time.Nanosecond) }},
		{"no timestamp", func(in *portssystem.DeviceStorageReport) { in.Storage.ObservedAt = time.Time{} }},
		{"duplicate channel", func(in *portssystem.DeviceStorageReport) {
			in.Channels = []domainsystem.StorageChannel{{Channel: 0}, {Channel: 0, Recording: true}}
		}},
		{"channel out of range", func(in *portssystem.DeviceStorageReport) {
			in.Channels = []domainsystem.StorageChannel{{Channel: 65536}}
		}},
		{"too many channels", func(in *portssystem.DeviceStorageReport) {
			in.Channels = make([]domainsystem.StorageChannel, 257)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := valid
			tc.edit(&in)
			if _, err := uc.Execute(t.Context(), in); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("error = %v, want invalid input", err)
			}
		})
	}
	if repo.calls != 0 {
		t.Fatalf("wrote %d invalid observations", repo.calls)
	}
	if _, err := uc.Execute(t.Context(), valid); err != nil || repo.calls != 1 || repo.in.CondominiumID != 12 || len(repo.in.Channels) != 2 {
		t.Fatalf("valid observation: calls=%d report=%+v error=%v", repo.calls, repo.in, err)
	}
}

func TestReportStorageNotifiesOnlyCommittedTransitions(t *testing.T) {
	now := time.Now()
	in := portssystem.DeviceStorageReport{
		DvrID: 1, Storage: domainsystem.DeviceStorage{State: domainsystem.StorageUnavailable, DiskCount: 1, FailedDisks: 1, ObservedAt: now},
	}
	repo := &storageRecorder{
		changes: portssystem.StorageAlertChanges{
			Opened: []domainsystem.Alert{{ID: 2}}, Resolved: []domainsystem.Alert{{ID: 3}},
		},
		err: errors.New("commit failed"),
	}
	notifier := &storageTestNotifier{}
	uc := ReportStorageUseCase{Repo: repo, OpenedNotifier: notifier, ResolvedNotifier: notifier, Now: func() time.Time { return now }}
	if _, err := uc.Execute(t.Context(), in); !errors.Is(err, repo.err) || len(notifier.opened)+len(notifier.resolved) != 0 {
		t.Fatalf("notifications on failed report: notifier=%v error=%v", notifier, err)
	}
	repo.err = nil
	if resolved, err := uc.Execute(t.Context(), in); err != nil || resolved != 1 ||
		len(notifier.opened) != 1 || notifier.opened[0] != 2 ||
		len(notifier.resolved) != 1 || notifier.resolved[0] != 3 {
		t.Fatalf("committed report: resolved=%d notifier=%v err=%v", resolved, notifier, err)
	}
}

type storageTestNotifier struct {
	opened, resolved []uint64
}

func (n *storageTestNotifier) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	n.opened = append(n.opened, alert.ID)
}

func (n *storageTestNotifier) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	n.resolved = append(n.resolved, alert.ID)
}
