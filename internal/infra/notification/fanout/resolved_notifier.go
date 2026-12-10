package fanout

import (
	"context"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ResolvedNotifier struct {
	items []portnotification.ResolvedAlertNotifier
}

func NewResolved(items ...portnotification.ResolvedAlertNotifier) *ResolvedNotifier {
	filtered := make([]portnotification.ResolvedAlertNotifier, 0, len(items))
	for _, item := range items {
		if item != nil {
			filtered = append(filtered, item)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return &ResolvedNotifier{items: filtered}
}

func (n *ResolvedNotifier) NotifyAlertResolved(ctx context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	for _, item := range n.items {
		item.NotifyAlertResolved(ctx, alert)
	}
}
