package webhook

import (
	"context"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type testEndpointTesterSpy struct {
	testEndpointID  uint64
	alertEndpointID uint64
	alertEvent      string
	alertPayload    domainsystem.Alert
	resp            domainsystem.WebhookDelivery
}

func (s *testEndpointTesterSpy) SendManagedTest(_ context.Context, endpointID uint64) (domainsystem.WebhookDelivery, error) {
	s.testEndpointID = endpointID
	return s.resp, nil
}

func (s *testEndpointTesterSpy) SendManagedAlertEvent(_ context.Context, endpointID uint64, webhookEvent string, alert domainsystem.Alert) (domainsystem.WebhookDelivery, error) {
	s.alertEndpointID = endpointID
	s.alertEvent = webhookEvent
	s.alertPayload = alert
	return s.resp, nil
}

func TestTestEndpointUseCase_ManualMode(t *testing.T) {
	spy := &testEndpointTesterSpy{resp: domainsystem.WebhookDelivery{ID: 9}}
	uc := TestEndpointUseCase{Tester: spy}

	out, err := uc.Execute(context.Background(), TestEndpointInput{EndpointID: 7})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if out.ID != 9 {
		t.Fatalf("delivery id=%d", out.ID)
	}
	if spy.testEndpointID != 7 {
		t.Fatalf("test endpoint id=%d", spy.testEndpointID)
	}
	if spy.alertEndpointID != 0 {
		t.Fatalf("unexpected alert path")
	}
}

func TestTestEndpointUseCase_SyntheticAlertMode(t *testing.T) {
	spy := &testEndpointTesterSpy{resp: domainsystem.WebhookDelivery{ID: 11}}
	uc := TestEndpointUseCase{Tester: spy}

	out, err := uc.Execute(context.Background(), TestEndpointInput{
		EndpointID: 12,
		Mode:       TestEndpointModeAlertOpened,
		Severity:   domainsystem.AlertSeverityHigh,
		Title:      "Falha simulada",
		Message:    "Teste controlado do webhook",
		Source:     "qa",
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if out.ID != 11 {
		t.Fatalf("delivery id=%d", out.ID)
	}
	if spy.alertEndpointID != 12 {
		t.Fatalf("alert endpoint id=%d", spy.alertEndpointID)
	}
	if spy.alertEvent != "system_alert.opened" {
		t.Fatalf("alert event=%s", spy.alertEvent)
	}
	if spy.alertPayload.AlertType != "WEBHOOK_TEST_EVENT" || spy.alertPayload.Title != "Falha simulada" {
		t.Fatalf("unexpected alert payload=%+v", spy.alertPayload)
	}
}
