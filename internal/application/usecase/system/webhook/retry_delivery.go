package webhook

import (
	"context"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type AlertReader interface {
	Get(ctx context.Context, alertID uint64) (domainsystem.Alert, error)
}

type RetryDeliveryUseCase struct {
	Repo   portssystem.SystemWebhookRepository
	Alerts AlertReader
	Tester EndpointTester
}

func (uc RetryDeliveryUseCase) Execute(ctx context.Context, deliveryID uint64) (domainsystem.WebhookDelivery, error) {
	if uc.Repo == nil {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Tester == nil {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: tester is required", ErrInvalidInput)
	}
	if deliveryID == 0 {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: delivery_id is required", ErrInvalidInput)
	}

	delivery, err := uc.Repo.GetWebhookDelivery(ctx, deliveryID)
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	if delivery.Status != domainsystem.WebhookDeliveryStatusFailed {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: only failed deliveries are retryable", ErrInvalidInput)
	}
	if delivery.EndpointScope != domainsystem.WebhookDeliveryScopeManaged || delivery.EndpointID == nil || *delivery.EndpointID == 0 {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: only managed deliveries are retryable", ErrInvalidInput)
	}

	if delivery.WebhookEvent == "system.webhook.test" {
		return uc.Tester.SendManagedTest(ctx, *delivery.EndpointID)
	}

	if uc.Alerts == nil {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: alerts repo is required", ErrInvalidInput)
	}
	if delivery.AlertID == 0 {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: alert_id is required for alert retry", ErrInvalidInput)
	}

	alert, err := uc.Alerts.Get(ctx, delivery.AlertID)
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	switch delivery.WebhookEvent {
	case "system_alert.opened", "system_alert.acknowledged", "system_alert.resolved":
		return uc.Tester.SendManagedAlertEvent(ctx, *delivery.EndpointID, delivery.WebhookEvent, alert)
	default:
		return domainsystem.WebhookDelivery{}, fmt.Errorf("%w: webhook_event is not retryable", ErrInvalidInput)
	}
}
