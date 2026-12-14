package notification

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type AlertNotifier interface {
	NotifyAlertOpened(ctx context.Context, alert domainsystem.Alert)
}

// EscalatedAlertNotifier delivers a severity change on an existing incident.
// Opening-only integrations must never receive a second opening in its place.
type EscalatedAlertNotifier interface {
	NotifyAlertEscalated(ctx context.Context, alert domainsystem.Alert)
}
