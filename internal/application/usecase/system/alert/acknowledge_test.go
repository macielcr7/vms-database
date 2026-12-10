package alert

import (
	"context"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type acknowledgedNotifierSpy struct {
	called bool
	alert  domainsystem.Alert
}

func (n *acknowledgedNotifierSpy) NotifyAlertAcknowledged(_ context.Context, alert domainsystem.Alert) {
	n.called = true
	n.alert = alert
}

type acknowledgeRepoStub struct {
	alert   domainsystem.Alert
	updated bool
	err     error
}

func (s *acknowledgeRepoStub) UpsertOpen(context.Context, domainsystem.AlertUpsertParams) (domainsystem.Alert, bool, error) {
	panic("unexpected call")
}

func (s *acknowledgeRepoStub) List(context.Context, portssystem.ListAlertsFilter) ([]domainsystem.Alert, error) {
	panic("unexpected call")
}

func (s *acknowledgeRepoStub) Count(context.Context, portssystem.ListAlertsFilter) (uint64, error) {
	panic("unexpected call")
}

func (s *acknowledgeRepoStub) Get(context.Context, uint64) (domainsystem.Alert, error) {
	panic("unexpected call")
}

func (s *acknowledgeRepoStub) Acknowledge(context.Context, uint64, portssystem.AcknowledgeAlertParams) (domainsystem.Alert, bool, error) {
	return s.alert, s.updated, s.err
}

func (s *acknowledgeRepoStub) Resolve(context.Context, uint64, portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	panic("unexpected call")
}

func TestAcknowledgeUseCase_NotifiesOnlyWhenUpdated(t *testing.T) {
	now := time.Date(2026, time.March, 10, 14, 0, 0, 0, time.UTC)
	repo := &acknowledgeRepoStub{
		alert: domainsystem.Alert{
			ID:           10,
			AlertType:    "DVR_OFFLINE",
			Acknowledged: true,
			UpdatedAt:    now,
		},
		updated: true,
	}
	notifier := &acknowledgedNotifierSpy{}
	uc := AcknowledgeUseCase{
		Repo:                 repo,
		AcknowledgedNotifier: notifier,
		Now:                  func() time.Time { return now },
	}

	out, err := uc.Execute(context.Background(), AcknowledgeInput{AlertID: 10})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if !out.Updated {
		t.Fatal("Updated=false want true")
	}
	if !notifier.called {
		t.Fatal("expected notifier call")
	}

	repo.updated = false
	notifier.called = false

	out, err = uc.Execute(context.Background(), AcknowledgeInput{AlertID: 10})
	if err != nil {
		t.Fatalf("Execute() second err=%v", err)
	}
	if out.Updated {
		t.Fatal("Updated=true want false")
	}
	if notifier.called {
		t.Fatal("expected notifier to stay idle when updated=false")
	}
}
