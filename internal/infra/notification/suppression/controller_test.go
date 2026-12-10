package suppression

import (
	"context"
	"errors"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type repoSpy struct {
	state     domainsystem.AlertNotificationState
	found     bool
	findErr   error
	upserts   []domainsystem.AlertNotificationStateUpsertParams
	upsertErr error
}

func (r *repoSpy) FindNotificationState(_ context.Context, _ uint64, _ string) (domainsystem.AlertNotificationState, bool, error) {
	return r.state, r.found, r.findErr
}

func (r *repoSpy) UpsertNotificationState(_ context.Context, p domainsystem.AlertNotificationStateUpsertParams) (domainsystem.AlertNotificationState, error) {
	r.upserts = append(r.upserts, p)
	if r.upsertErr != nil {
		return domainsystem.AlertNotificationState{}, r.upsertErr
	}
	return domainsystem.AlertNotificationState{
		AlertID:              p.AlertID,
		Channel:              p.Channel,
		LastNotifiedSeverity: p.Severity,
		LastNotifiedAt:       p.NotifiedAt,
		NotificationCount:    uint64(len(r.upserts)),
	}, nil
}

func (r *repoSpy) SetNotificationStateRemoteResource(_ context.Context, _ domainsystem.AlertNotificationStateRemoteResourceParams) (domainsystem.AlertNotificationState, bool, error) {
	return domainsystem.AlertNotificationState{}, false, nil
}

func TestController_ShouldNotify_FirstDelivery(t *testing.T) {
	controller := New(&repoSpy{}, Config{Channel: "slack", ReNotifyWindow: 15 * time.Minute})
	if !controller.ShouldNotify(context.Background(), domainsystem.Alert{ID: 1, Severity: domainsystem.AlertSeverityHigh}) {
		t.Fatalf("expected first delivery to notify")
	}
}

func TestController_ShouldNotify_SuppressesInsideWindow(t *testing.T) {
	controller := New(&repoSpy{
		found: true,
		state: domainsystem.AlertNotificationState{
			AlertID:              1,
			Channel:              "slack",
			LastNotifiedSeverity: domainsystem.AlertSeverityHigh,
			LastNotifiedAt:       time.Now().Add(-5 * time.Minute),
		},
	}, Config{Channel: "slack", ReNotifyWindow: 15 * time.Minute})

	if controller.ShouldNotify(context.Background(), domainsystem.Alert{ID: 1, Severity: domainsystem.AlertSeverityHigh}) {
		t.Fatalf("expected alert to be suppressed inside re-notify window")
	}
}

func TestController_ShouldNotify_AllowsSeverityEscalation(t *testing.T) {
	controller := New(&repoSpy{
		found: true,
		state: domainsystem.AlertNotificationState{
			AlertID:              1,
			Channel:              "email",
			LastNotifiedSeverity: domainsystem.AlertSeverityHigh,
			LastNotifiedAt:       time.Now(),
		},
	}, Config{Channel: "email", ReNotifyWindow: time.Hour})

	if !controller.ShouldNotify(context.Background(), domainsystem.Alert{ID: 1, Severity: domainsystem.AlertSeverityCritical}) {
		t.Fatalf("expected severity escalation to bypass suppression")
	}
}

func TestController_ShouldNotify_FailsOpenOnLookupError(t *testing.T) {
	controller := New(&repoSpy{findErr: errors.New("db down")}, Config{Channel: "email", ReNotifyWindow: time.Hour})
	if !controller.ShouldNotify(context.Background(), domainsystem.Alert{ID: 1, Severity: domainsystem.AlertSeverityHigh}) {
		t.Fatalf("expected lookup failure to fail open")
	}
}

func TestController_Collapse_UsesLatestAlertPerID(t *testing.T) {
	controller := New(&repoSpy{}, Config{Channel: "slack"})
	items := controller.Collapse([]domainsystem.Alert{
		{ID: 10, Title: "first", Severity: domainsystem.AlertSeverityHigh},
		{ID: 20, Title: "other", Severity: domainsystem.AlertSeverityHigh},
		{ID: 10, Title: "latest", Severity: domainsystem.AlertSeverityCritical},
	})
	if len(items) != 2 {
		t.Fatalf("len=%d want 2", len(items))
	}
	if items[0].Title != "latest" {
		t.Fatalf("title=%q want latest", items[0].Title)
	}
}

func TestController_MarkDelivered_CollapsesAndPersists(t *testing.T) {
	repo := &repoSpy{}
	controller := New(repo, Config{Channel: "slack"})

	controller.MarkDelivered(context.Background(), []domainsystem.Alert{
		{ID: 10, Severity: domainsystem.AlertSeverityHigh},
		{ID: 10, Severity: domainsystem.AlertSeverityCritical},
		{ID: 20, Severity: domainsystem.AlertSeverityHigh},
	})

	if len(repo.upserts) != 2 {
		t.Fatalf("upserts=%d want 2", len(repo.upserts))
	}
	if repo.upserts[0].AlertID != 10 || repo.upserts[0].Severity != domainsystem.AlertSeverityCritical {
		t.Fatalf("first upsert=%+v", repo.upserts[0])
	}
}
