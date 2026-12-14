package devicehealth

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type signalRecorder struct {
	reports, notifications int
	opened                 int
	open                   *domainsystem.Alert
	escalation             *domainsystem.Alert
	escalated              []domainsystem.Alert
	alerts                 []domainsystem.Alert
	err                    error
}

func (f *signalRecorder) ReportDeviceConnectivity(context.Context, portssystem.DeviceSignal) (portssystem.DeviceAlertChanges, error) {
	f.reports++
	return portssystem.DeviceAlertChanges{Opened: f.open, Escalated: f.escalation, Resolved: f.alerts}, f.err
}

func (f *signalRecorder) NotifyAlertOpened(context.Context, domainsystem.Alert) {
	f.opened++
}

func (f *signalRecorder) NotifyAlertEscalated(_ context.Context, alert domainsystem.Alert) {
	f.escalated = append(f.escalated, alert)
}

func (f *signalRecorder) NotifyAlertResolved(context.Context, domainsystem.Alert) {
	f.notifications++
}

func TestReportConnectivityValidatesObservationBeforeWriting(t *testing.T) {
	now := time.Now().UTC()
	f := &signalRecorder{}
	uc := ReportConnectivityUseCase{Repo: f, ResolvedNotifier: f, Now: func() time.Time { return now }}
	channel, invalidChannel := uint32(0), uint32(math.MaxInt32+1)
	camera, invalidCamera := uint64(2), uint64(0)
	for _, signal := range []portssystem.DeviceSignal{
		{ObservedAt: now},
		{DvrID: 1},
		{DvrID: 1, ObservedAt: now.Add(-90*time.Second - time.Nanosecond)},
		{DvrID: 1, ObservedAt: now.Add(time.Nanosecond)},
		{DvrID: 1, ObservedAt: now, CameraID: &camera},
		{DvrID: 1, ObservedAt: now, Channel: &channel},
		{DvrID: 1, ObservedAt: now, CameraID: &invalidCamera, Channel: &channel},
		{DvrID: 1, ObservedAt: now, CameraID: &camera, Channel: &invalidChannel},
	} {
		if _, err := uc.Execute(t.Context(), signal); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input for %+v, got %v", signal, err)
		}
	}
	if f.reports != 0 {
		t.Fatal("invalid signal reached repository")
	}
	for _, signal := range []portssystem.DeviceSignal{
		{DvrID: 1, ObservedAt: now.Add(-90 * time.Second)},
		{DvrID: 1, ObservedAt: now, CameraID: &camera, Channel: &channel},
	} {
		if count, err := uc.Execute(t.Context(), signal); err != nil || count != 0 {
			t.Fatalf("valid signal rejected: %d %v", count, err)
		}
	}
	if f.reports != 2 || f.notifications != 0 {
		t.Fatalf("reports=%d notifications=%d", f.reports, f.notifications)
	}
}

func TestReportConnectivityNotifiesOnlyCommittedResolutions(t *testing.T) {
	channel, camera := uint32(1), uint64(9)
	in := portssystem.DeviceSignal{DvrID: 1, ObservedAt: time.Now(), CameraID: &camera, Channel: &channel}
	f := &signalRecorder{alerts: []domainsystem.Alert{{ID: 1}, {ID: 2}}, err: errors.New("commit failed")}
	f.open = &domainsystem.Alert{ID: 3}
	uc := ReportConnectivityUseCase{Repo: f, OpenedNotifier: f, ResolvedNotifier: f}
	if count, err := uc.Execute(t.Context(), in); !errors.Is(err, f.err) || count != 0 || f.notifications != 0 || f.opened != 0 {
		t.Fatalf("failed transaction count=%d notifications=%d err=%v", count, f.notifications, err)
	}
	f.err = nil
	if count, err := uc.Execute(t.Context(), in); err != nil || count != 2 || f.notifications != 2 || f.opened != 1 {
		t.Fatalf("successful transaction count=%d notifications=%d err=%v", count, f.notifications, err)
	}
}

func TestReportConnectivityEscalatesOnlyCommittedIncident(t *testing.T) {
	channel, camera := uint32(1), uint64(9)
	in := portssystem.DeviceSignal{DvrID: 1, ObservedAt: time.Now(), CameraID: &camera, Channel: &channel,
		Quality: &domainsystem.VideoQuality{State: domainsystem.VideoAbsent, Mode: "tcp", Profile: "main", WindowMS: 10000}}
	incident := domainsystem.Alert{ID: 17, AlertType: domainsystem.VideoDegraded, Severity: domainsystem.AlertSeverityHigh, Acknowledged: true}
	f := &signalRecorder{escalation: &incident, err: errors.New("commit failed")}
	uc := ReportConnectivityUseCase{Repo: f, OpenedNotifier: f, EscalatedNotifier: f, ResolvedNotifier: f}
	if _, err := uc.Execute(t.Context(), in); !errors.Is(err, f.err) || len(f.escalated) != 0 {
		t.Fatalf("rolled-back escalation delivered: %+v err=%v", f.escalated, err)
	}
	f.err = nil
	if count, err := uc.Execute(t.Context(), in); err != nil || count != 0 || len(f.escalated) != 1 ||
		f.escalated[0] != incident || f.opened != 0 || f.notifications != 0 {
		t.Fatalf("escalation should preserve acknowledgment without opening or resolving: %+v err=%v", f, err)
	}
}

func TestReportConnectivityRequiresCameraForVideoQuality(t *testing.T) {
	channel, camera := uint32(0), uint64(11)
	f := &signalRecorder{}
	uc := ReportConnectivityUseCase{Repo: f}
	in := portssystem.DeviceSignal{
		DvrID: 9, ObservedAt: time.Now(),
		Quality: &domainsystem.VideoQuality{State: domainsystem.VideoOK, Mode: "tcp", Profile: "sub", FPS: 15, WindowMS: 10000},
	}
	if _, err := uc.Execute(t.Context(), in); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("quality without a camera: %v", err)
	}
	in.CameraID, in.Channel, in.Quality.FPS = &camera, &channel, 0
	if _, err := uc.Execute(t.Context(), in); !errors.Is(err, ErrInvalidInput) || f.reports != 0 {
		t.Fatalf("positive signal without frames: %v", err)
	}
	in.Quality.State = domainsystem.VideoAbsent
	if _, err := uc.Execute(t.Context(), in); err != nil || f.reports != 1 {
		t.Fatalf("valid negative camera observation: %v", err)
	}
}
