package webhook

import (
	"context"
	"errors"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type retryRepoStub struct {
	delivery domainsystem.WebhookDelivery
	err      error
}

func (s retryRepoStub) ListWebhookEndpoints(context.Context, portssystem.ListWebhookEndpointsFilter) ([]domainsystem.WebhookEndpoint, error) {
	return nil, errors.New("unexpected")
}
func (s retryRepoStub) ListActiveWebhookDispatchTargets(context.Context) ([]domainsystem.WebhookDispatchTarget, error) {
	return nil, errors.New("unexpected")
}
func (s retryRepoStub) GetWebhookDispatchTarget(context.Context, uint64) (domainsystem.WebhookDispatchTarget, error) {
	return domainsystem.WebhookDispatchTarget{}, errors.New("unexpected")
}
func (s retryRepoStub) CreateWebhookEndpoint(context.Context, domainsystem.WebhookEndpointParams) (domainsystem.WebhookEndpoint, error) {
	return domainsystem.WebhookEndpoint{}, errors.New("unexpected")
}
func (s retryRepoStub) UpdateWebhookEndpoint(context.Context, uint64, portssystem.UpdateWebhookEndpointParams) (domainsystem.WebhookEndpoint, error) {
	return domainsystem.WebhookEndpoint{}, errors.New("unexpected")
}
func (s retryRepoStub) DeleteWebhookEndpoint(context.Context, uint64) (bool, error) {
	return false, errors.New("unexpected")
}
func (s retryRepoStub) RecordWebhookDelivery(context.Context, portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	return domainsystem.WebhookDelivery{}, errors.New("unexpected")
}
func (s retryRepoStub) GetWebhookDelivery(_ context.Context, _ uint64) (domainsystem.WebhookDelivery, error) {
	return s.delivery, s.err
}
func (s retryRepoStub) ListWebhookDeliveries(context.Context, portssystem.ListWebhookDeliveriesFilter) ([]domainsystem.WebhookDelivery, error) {
	return nil, errors.New("unexpected")
}
func (s retryRepoStub) ClaimDueWebhookDeliveries(context.Context, time.Time, uint32, time.Duration) ([]domainsystem.WebhookDelivery, error) {
	return nil, errors.New("unexpected")
}
func (s retryRepoStub) FinalizeWebhookDeliveryRetry(context.Context, uint64) error {
	return errors.New("unexpected")
}

type retryAlertReaderStub struct {
	alert domainsystem.Alert
	err   error
}

func (s retryAlertReaderStub) Get(context.Context, uint64) (domainsystem.Alert, error) {
	return s.alert, s.err
}

type retryTesterSpy struct {
	testEndpointID   uint64
	alertEndpointID  uint64
	alertWebhookName string
	alert            domainsystem.Alert
	resp             domainsystem.WebhookDelivery
}

func (s *retryTesterSpy) SendManagedTest(_ context.Context, endpointID uint64) (domainsystem.WebhookDelivery, error) {
	s.testEndpointID = endpointID
	return s.resp, nil
}

func (s *retryTesterSpy) SendManagedAlertEvent(_ context.Context, endpointID uint64, webhookEvent string, alert domainsystem.Alert) (domainsystem.WebhookDelivery, error) {
	s.alertEndpointID = endpointID
	s.alertWebhookName = webhookEvent
	s.alert = alert
	return s.resp, nil
}

func TestRetryDeliveryUseCase_RetriesManagedTest(t *testing.T) {
	endpointID := uint64(7)
	expected := domainsystem.WebhookDelivery{ID: 99}
	tester := &retryTesterSpy{resp: expected}
	uc := RetryDeliveryUseCase{
		Repo: retryRepoStub{delivery: domainsystem.WebhookDelivery{
			ID:            15,
			EndpointID:    &endpointID,
			EndpointScope: domainsystem.WebhookDeliveryScopeManaged,
			WebhookEvent:  "system.webhook.test",
			Status:        domainsystem.WebhookDeliveryStatusFailed,
		}},
		Tester: tester,
	}

	got, err := uc.Execute(context.Background(), 15)
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if got.ID != expected.ID || tester.testEndpointID != endpointID {
		t.Fatalf("got=%+v tester=%+v", got, tester)
	}
}

func TestRetryDeliveryUseCase_RetriesManagedAlertEvent(t *testing.T) {
	endpointID := uint64(8)
	expected := domainsystem.WebhookDelivery{ID: 100}
	alert := domainsystem.Alert{ID: 91, AlertType: "DVR_OFFLINE"}
	tester := &retryTesterSpy{resp: expected}
	uc := RetryDeliveryUseCase{
		Repo: retryRepoStub{delivery: domainsystem.WebhookDelivery{
			ID:            22,
			EndpointID:    &endpointID,
			EndpointScope: domainsystem.WebhookDeliveryScopeManaged,
			AlertID:       91,
			WebhookEvent:  "system_alert.resolved",
			Status:        domainsystem.WebhookDeliveryStatusFailed,
		}},
		Alerts: retryAlertReaderStub{alert: alert},
		Tester: tester,
	}

	got, err := uc.Execute(context.Background(), 22)
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if got.ID != expected.ID || tester.alertEndpointID != endpointID || tester.alertWebhookName != "system_alert.resolved" || tester.alert.ID != 91 {
		t.Fatalf("got=%+v tester=%+v", got, tester)
	}
}

func TestRetryDeliveryUseCase_PreservesEscalationEvent(t *testing.T) {
	id := uint64(8)
	tester := &retryTesterSpy{}
	uc := RetryDeliveryUseCase{
		Repo: retryRepoStub{delivery: domainsystem.WebhookDelivery{
			ID: 42, EndpointID: &id, EndpointScope: domainsystem.WebhookDeliveryScopeManaged, AlertID: 91,
			WebhookEvent: "system_alert.escalated", Status: domainsystem.WebhookDeliveryStatusFailed,
		}},
		Alerts: retryAlertReaderStub{alert: domainsystem.Alert{ID: 91, AlertType: domainsystem.VideoDegraded, Severity: domainsystem.AlertSeverityHigh}},
		Tester: tester,
	}
	if _, err := uc.Execute(t.Context(), 42); err != nil || tester.alertEndpointID != id ||
		tester.alertWebhookName != "system_alert.escalated" || tester.alert.ID != 91 {
		t.Fatalf("tester=%+v err=%v", tester, err)
	}
}

func TestRetryDeliveryUseCase_RejectsNonRetryableDelivery(t *testing.T) {
	endpointID := uint64(7)
	uc := RetryDeliveryUseCase{
		Repo: retryRepoStub{delivery: domainsystem.WebhookDelivery{
			ID:            15,
			EndpointID:    &endpointID,
			EndpointScope: domainsystem.WebhookDeliveryScopeEnvironment,
			Status:        domainsystem.WebhookDeliveryStatusFailed,
		}},
		Tester: &retryTesterSpy{},
	}

	_, err := uc.Execute(context.Background(), 15)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err=%v", err)
	}
}

func TestRetryDeliveryUseCase_PropagatesNotFound(t *testing.T) {
	uc := RetryDeliveryUseCase{
		Repo:   retryRepoStub{err: portscommon.ErrNotFound},
		Tester: &retryTesterSpy{},
	}

	_, err := uc.Execute(context.Background(), 999)
	if !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}
