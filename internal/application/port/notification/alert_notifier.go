package notification

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type AlertNotifier interface {
	NotifyAlertOpened(ctx context.Context, alert domainsystem.Alert)
}
