package alert

import (
	"context"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type resolvedNotifierSpy struct {
	called bool
	alert  domainsystem.Alert
}

func (n *resolvedNotifierSpy) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	n.called = true
	n.alert = alert
}

type resolveRepoSpy struct {
	alert   domainsystem.Alert
	updated bool
	err     error
}

func (r *resolveRepoSpy) UpsertOpen(context.Context, domainsystem.AlertUpsertParams) (domainsystem.Alert, bool, error) {
	return domainsystem.Alert{}, false, nil
}

func (r *resolveRepoSpy) List(context.Context, portssystem.ListAlertsFilter) ([]domainsystem.Alert, error) {
	return nil, nil
}

func (r *resolveRepoSpy) Count(context.Context, portssystem.ListAlertsFilter) (uint64, error) {
	return 0, nil
}

func (r *resolveRepoSpy) Get(context.Context, uint64) (domainsystem.Alert, error) {
	return domainsystem.Alert{}, nil
}

func (r *resolveRepoSpy) Acknowledge(context.Context, uint64, portssystem.AcknowledgeAlertParams) (domainsystem.Alert, bool, error) {
	return domainsystem.Alert{}, false, nil
}

func (r *resolveRepoSpy) Resolve(context.Context, uint64, portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	return r.alert, r.updated, r.err
}

func TestResolveUseCase_NotifiesOnlyWhenUpdated(t *testing.T) {
	repo := &resolveRepoSpy{
		alert:   domainsystem.Alert{ID: 15, AlertType: "DVR_OFFLINE", Resolved: true},
		updated: true,
	}
	notifier := &resolvedNotifierSpy{}
	uc := ResolveUseCase{
		Repo:             repo,
		ResolvedNotifier: notifier,
		Now:              func() time.Time { return time.Unix(100, 0).UTC() },
	}

	out, err := uc.Execute(context.Background(), ResolveInput{AlertID: 15})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if !out.Updated || !notifier.called || notifier.alert.ID != 15 {
		t.Fatalf("unexpected notify result: out=%+v called=%v alert=%+v", out, notifier.called, notifier.alert)
	}

	notifier.called = false
	repo.updated = false
	_, err = uc.Execute(context.Background(), ResolveInput{AlertID: 15})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if notifier.called {
		t.Fatalf("expected notifier not to be called when updated=false")
	}
}
