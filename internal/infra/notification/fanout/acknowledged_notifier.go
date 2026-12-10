package fanout

import (
	"context"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type AcknowledgedNotifier struct {
	items []portnotification.AcknowledgedAlertNotifier
}

func NewAcknowledged(items ...portnotification.AcknowledgedAlertNotifier) *AcknowledgedNotifier {
	filtered := make([]portnotification.AcknowledgedAlertNotifier, 0, len(items))
	for _, item := range items {
		if item != nil {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return &AcknowledgedNotifier{items: filtered}
}

func (n *AcknowledgedNotifier) NotifyAlertAcknowledged(ctx context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	for _, item := range n.items {
		item.NotifyAlertAcknowledged(ctx, alert)
	}
}
