package alert

import (
	"context"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type notifierSpy struct {
	called bool
	alert  domainsystem.Alert
}

func (n *notifierSpy) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	n.called = true
	n.alert = alert
}

type fakeAlertRepo struct {
	upsertAlert        domainsystem.Alert
	upsertDeduplicated bool
	upsertErr          error

	lastUpsert domainsystem.AlertUpsertParams
}

func (f *fakeAlertRepo) UpsertOpen(_ context.Context, p domainsystem.AlertUpsertParams) (domainsystem.Alert, bool, error) {
	f.lastUpsert = p
	return f.upsertAlert, f.upsertDeduplicated, f.upsertErr
}

func (f *fakeAlertRepo) List(context.Context, portssystem.ListAlertsFilter) ([]domainsystem.Alert, error) {
	return nil, nil
}

func (f *fakeAlertRepo) Count(context.Context, portssystem.ListAlertsFilter) (uint64, error) {
	return 0, nil
}

func (f *fakeAlertRepo) Get(context.Context, uint64) (domainsystem.Alert, error) {
	return domainsystem.Alert{}, nil
}

func (f *fakeAlertRepo) Acknowledge(context.Context, uint64, portssystem.AcknowledgeAlertParams) (domainsystem.Alert, bool, error) {
	return domainsystem.Alert{}, false, nil
}

func (f *fakeAlertRepo) Resolve(context.Context, uint64, portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	return domainsystem.Alert{}, false, nil
}

func TestUpsertUseCase_ValidatesAndNormalizes(t *testing.T) {
	resourceType := " camera "
	resourceID := uint64(9)
	repo := &fakeAlertRepo{upsertAlert: domainsystem.Alert{ID: 1}}
	uc := UpsertUseCase{Repo: repo}

	out, err := uc.Execute(context.Background(), UpsertInput{
		AlertType:    " CAMERA_OFFLINE ",
		Severity:     domainsystem.AlertSeverityHigh,
		Title:        " Camera offline ",
		Message:      " down ",
		Source:       " vms-engine ",
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if out.Alert.ID != 1 {
		t.Fatalf("alert_id=%d want 1", out.Alert.ID)
	}
	if repo.lastUpsert.AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%q want CAMERA_OFFLINE", repo.lastUpsert.AlertType)
	}
	if repo.lastUpsert.ResourceType == nil || *repo.lastUpsert.ResourceType != "camera" {
		t.Fatalf("resource_type=%v want camera", repo.lastUpsert.ResourceType)
	}
}

func TestListUseCase_DefaultLimit(t *testing.T) {
	repo := &fakeAlertRepo{}
	uc := ListUseCase{Repo: repo}

	if _, err := uc.Execute(context.Background(), ListInput{}); err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
}

func TestUpsertUseCase_RoutesOpenedAndRepeatedAlertsToDifferentNotifiers(t *testing.T) {
	repo := &fakeAlertRepo{
		upsertAlert: domainsystem.Alert{ID: 7, AlertType: "CONVERSION_FAILED"},
	}
	opened := &notifierSpy{}
	repeated := &notifierSpy{}
	uc := UpsertUseCase{Repo: repo, OpenedNotifier: opened, RepeatNotifier: repeated}

	_, err := uc.Execute(context.Background(), UpsertInput{
		AlertType: "CONVERSION_FAILED",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "Conversion failed",
		Message:   "retry exhausted",
		Source:    "vms-convert",
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if !opened.called {
		t.Fatalf("expected opened notifier to be called")
	}
	if repeated.called {
		t.Fatalf("did not expect repeated notifier for new alert")
	}

	opened.called = false
	repeated.called = false
	repo.upsertDeduplicated = true
	_, err = uc.Execute(context.Background(), UpsertInput{
		AlertType: "CONVERSION_FAILED",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "Conversion failed",
		Message:   "retry exhausted",
		Source:    "vms-convert",
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if opened.called {
		t.Fatalf("did not expect opened notifier for deduplicated alert")
	}
	if !repeated.called {
		t.Fatalf("expected repeated notifier for deduplicated alert")
	}
}
