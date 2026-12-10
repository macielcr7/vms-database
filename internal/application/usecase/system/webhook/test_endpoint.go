package webhook

import (
	"context"
	"fmt"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type TestEndpointMode string

const (
	TestEndpointModeManual      TestEndpointMode = "manual"
	TestEndpointModeAlertOpened TestEndpointMode = "alert_opened"
)

type EndpointTester interface {
	SendManagedTest(ctx context.Context, endpointID uint64) (domainsystem.WebhookDelivery, error)
	SendManagedAlertEvent(ctx context.Context, endpointID uint64, webhookEvent string, alert domainsystem.Alert) (domainsystem.WebhookDelivery, error)
}

type TestEndpointInput struct {
	EndpointID uint64
	Mode       TestEndpointMode
	Severity   domainsystem.AlertSeverity
	Title      string
	Message    string
	Source     string
}

func (in TestEndpointInput) Normalize() TestEndpointInput {
	in.Mode = TestEndpointMode(strings.TrimSpace(strings.ToLower(string(in.Mode))))
	if in.Mode == "" {
		in.Mode = TestEndpointModeManual
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Message = strings.TrimSpace(in.Message)
	in.Source = strings.TrimSpace(in.Source)
	if in.Severity == "" {
		in.Severity = domainsystem.AlertSeverityMedium
	}
	if in.Title == "" {
		in.Title = "Teste manual de webhook"
	}
	if in.Message == "" {
		in.Message = "Evento sintético disparado manualmente a partir do VMS."
	}
	if in.Source == "" {
		in.Source = "vms-admin-ui"
	}
	return in
}

func (in TestEndpointInput) IsValid() bool {
	if in.EndpointID == 0 {
		return false
	}
	switch in.Mode {
	case TestEndpointModeManual:
		return true
	case TestEndpointModeAlertOpened:
		return in.Severity.IsValid() && in.Title != "" && in.Message != "" && in.Source != ""
	default:
		return false
	}
}

type TestEndpointUseCase struct {
	Tester EndpointTester
}

func (uc TestEndpointUseCase) Execute(ctx context.Context, in TestEndpointInput) (domainsystem.WebhookDelivery, error) {
	if uc.Tester == nil {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: tester is required", ErrInvalidInput)
	}
	in = in.Normalize()
	if !in.IsValid() {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: invalid test input", ErrInvalidInput)
	}
	if in.Mode == TestEndpointModeManual {
		return uc.Tester.SendManagedTest(ctx, in.EndpointID)
	}

	now := time.Now().UTC()
	return uc.Tester.SendManagedAlertEvent(ctx, in.EndpointID, "system_alert.opened", domainsystem.Alert{
		ID:        0,
		AlertType: "WEBHOOK_TEST_EVENT",
		Severity:  in.Severity,
		Title:     in.Title,
		Message:   in.Message,
		Source:    in.Source,
		CreatedAt: now,
		UpdatedAt: now,
	})
}
