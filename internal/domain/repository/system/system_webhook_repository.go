package system

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ListWebhookEndpointsFilter struct {
	Status *domainsystem.WebhookEndpointStatus
}

type UpdateWebhookEndpointParams struct {
	Name                string
	Description         *string
	URL                 string
	Status              domainsystem.WebhookEndpointStatus
	MinSeverity         domainsystem.AlertSeverity
	TimeoutSeconds      uint32
	RetryMaxAttempts    uint32
	RetryBackoffSeconds uint32
	BearerToken         *string
	ClearBearerToken    bool
	Secret              *string
	ClearSecret         bool
}

type RecordWebhookDeliveryParams struct {
	EndpointID          *uint64
	EndpointName        string
	EndpointURL         string
	EndpointScope       domainsystem.WebhookDeliveryScope
	AlertID             uint64
	WebhookEvent        string
	Status              domainsystem.WebhookDeliveryStatus
	HTTPStatus          *uint32
	DurationMs          uint32
	ErrorMessage        *string
	RetryOfDeliveryID   *uint64
	AttemptNumber       uint32
	MaxAttempts         uint32
	RetryBackoffSeconds uint32
	NextAttemptAt       *time.Time
	PayloadJSON         *string
	AttemptedAt         time.Time
}

type ListWebhookDeliveriesFilter struct {
	EndpointID   *uint64
	Status       *domainsystem.WebhookDeliveryStatus
	WebhookEvent *string
	Limit        uint32
	Offset       uint32
}

type SystemWebhookRepository interface {
	ListWebhookEndpoints(ctx context.Context, filter ListWebhookEndpointsFilter) ([]domainsystem.WebhookEndpoint, error)
	ListActiveWebhookDispatchTargets(ctx context.Context) ([]domainsystem.WebhookDispatchTarget, error)
	GetWebhookDispatchTarget(ctx context.Context, endpointID uint64) (domainsystem.WebhookDispatchTarget, error)
	CreateWebhookEndpoint(ctx context.Context, p domainsystem.WebhookEndpointParams) (domainsystem.WebhookEndpoint, error)
	UpdateWebhookEndpoint(ctx context.Context, endpointID uint64, p UpdateWebhookEndpointParams) (domainsystem.WebhookEndpoint, error)
	DeleteWebhookEndpoint(ctx context.Context, endpointID uint64) (bool, error)
	RecordWebhookDelivery(ctx context.Context, p RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error)
	GetWebhookDelivery(ctx context.Context, deliveryID uint64) (domainsystem.WebhookDelivery, error)
	ListWebhookDeliveries(ctx context.Context, filter ListWebhookDeliveriesFilter) ([]domainsystem.WebhookDelivery, error)
	ClaimDueWebhookDeliveries(ctx context.Context, now time.Time, limit uint32, staleAfter time.Duration) ([]domainsystem.WebhookDelivery, error)
	FinalizeWebhookDeliveryRetry(ctx context.Context, deliveryID uint64) error
}
