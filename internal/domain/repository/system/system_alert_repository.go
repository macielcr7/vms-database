package system

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ListAlertsFilter struct {
	Resolved     *bool
	Acknowledged *bool
	Severity     *domainsystem.AlertSeverity
	Source       *string
	AlertType    *string
	ResourceType *string
	ResourceID   *uint64
	Limit        uint32
	Offset       uint32
}

type AcknowledgeAlertParams struct {
	AcknowledgedBy *uint64
	AcknowledgedAt time.Time
}

type ResolveAlertParams struct {
	ResolvedAt time.Time
}

// ConversionRecovery identifies the generation whose validated MP4 replaced
// the source. A recording and a replay can share the same numeric ID.
type ConversionRecovery struct {
	ResourceType string
	ResourceID   uint64
	Generation   uint64
}

type ConversionAlertRepository interface {
	ResolveRecoveredConversion(ctx context.Context, recovery ConversionRecovery) (domainsystem.Alert, bool, error)
}

type SystemAlertRepository interface {
	UpsertOpen(ctx context.Context, p domainsystem.AlertUpsertParams) (domainsystem.Alert, bool, error)
	List(ctx context.Context, filter ListAlertsFilter) ([]domainsystem.Alert, error)
	Count(ctx context.Context, filter ListAlertsFilter) (uint64, error)
	Get(ctx context.Context, alertID uint64) (domainsystem.Alert, error)
	Acknowledge(ctx context.Context, alertID uint64, p AcknowledgeAlertParams) (domainsystem.Alert, bool, error)
	Resolve(ctx context.Context, alertID uint64, p ResolveAlertParams) (domainsystem.Alert, bool, error)
}
