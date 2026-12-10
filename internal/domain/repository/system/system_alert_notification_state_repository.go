package system

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type AlertNotificationStateRepository interface {
	FindNotificationState(ctx context.Context, alertID uint64, channel string) (domainsystem.AlertNotificationState, bool, error)
	UpsertNotificationState(ctx context.Context, p domainsystem.AlertNotificationStateUpsertParams) (domainsystem.AlertNotificationState, error)
	SetNotificationStateRemoteResource(ctx context.Context, p domainsystem.AlertNotificationStateRemoteResourceParams) (domainsystem.AlertNotificationState, bool, error)
}
