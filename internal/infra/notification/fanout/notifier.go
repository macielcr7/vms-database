package fanout

import (
	"context"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type Notifier struct {
	items []portnotification.AlertNotifier
}

func New(items ...portnotification.AlertNotifier) *Notifier {
	filtered := make([]portnotification.AlertNotifier, 0, len(items))
	for _, item := range items {
		if item != nil {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return &Notifier{items: filtered}
}

func (n *Notifier) NotifyAlertOpened(ctx context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	for _, item := range n.items {
		item.NotifyAlertOpened(ctx, alert)
	}
}

func (n *Notifier) NotifyAlertEscalated(ctx context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	for _, item := range n.items {
		if target, ok := item.(portnotification.EscalatedAlertNotifier); ok {
			target.NotifyAlertEscalated(ctx, alert)
		}
	}
}
