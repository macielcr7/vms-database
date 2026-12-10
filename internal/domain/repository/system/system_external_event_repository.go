package system

import (
	"context"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type ExternalEventCreateParams struct {
	AlertID        uint64
	EventType      string
	Severity       domainsystem.AlertSeverity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Deduplicated   bool
	CorrelationID  *string
	RequestID      *string
	IdempotencyKey *string
	SourceService  *string
	RawPayloadJSON string
}

type SystemExternalEventRepository interface {
	CreateExternalEvent(ctx context.Context, p ExternalEventCreateParams) (domainsystem.ExternalEvent, error)
}
