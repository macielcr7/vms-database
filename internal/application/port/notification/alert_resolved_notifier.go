package notification

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ResolvedAlertNotifier interface {
	NotifyAlertResolved(ctx context.Context, alert domainsystem.Alert)
}
