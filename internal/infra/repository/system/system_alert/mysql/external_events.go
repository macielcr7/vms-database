package mysql

import (
	"context"
	"database/sql"
	"errors"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

func (r *Repository) CreateExternalEvent(ctx context.Context, p portssystem.ExternalEventCreateParams) (domainsystem.ExternalEvent, error) {
	res, err := r.db.ExecContext(ctx, `
INSERT INTO system_external_events (
  alert_id, event_type, severity, title, message, source, resource_type, resource_id,
  deduplicated, correlation_id, request_id, idempotency_key, source_service, raw_payload_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`,
		p.AlertID,
		p.EventType,
		string(p.Severity),
		p.Title,
		p.Message,
		p.Source,
		nullableStringValue(p.ResourceType),
		nullableUint64Value(p.ResourceID),
		p.Deduplicated,
		nullableStringValue(p.CorrelationID),
		nullableStringValue(p.RequestID),
		nullableStringValue(p.IdempotencyKey),
		nullableStringValue(p.SourceService),
		p.RawPayloadJSON,
	)
	if err != nil {
		return domainsystem.ExternalEvent{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return domainsystem.ExternalEvent{}, err
	}
	return r.getExternalEvent(ctx, uint64(id))
}

func (r *Repository) getExternalEvent(ctx context.Context, externalEventID uint64) (domainsystem.ExternalEvent, error) {
	row := r.db.QueryRowContext(ctx, `
SELECT
  id, alert_id, event_type, severity, title, message, source, resource_type, resource_id,
  deduplicated, correlation_id, request_id, idempotency_key, source_service, raw_payload_json, created_at
FROM system_external_events
WHERE id = ?
`, externalEventID)
	return scanExternalEvent(row)
}

func scanExternalEvent(scanner rowScanner) (domainsystem.ExternalEvent, error) {
	var (
		item           domainsystem.ExternalEvent
		severity       string
		resourceType   sql.NullString
		resourceID     sql.NullInt64
		correlationID  sql.NullString
		requestID      sql.NullString
		idempotencyKey sql.NullString
		sourceService  sql.NullString
	)
	if err := scanner.Scan(
		&item.ID,
		&item.AlertID,
		&item.EventType,
		&severity,
		&item.Title,
		&item.Message,
		&item.Source,
		&resourceType,
		&resourceID,
		&item.Deduplicated,
		&correlationID,
		&requestID,
		&idempotencyKey,
		&sourceService,
		&item.RawPayloadJSON,
		&item.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.ExternalEvent{}, portscommon.ErrNotFound
		}
		return domainsystem.ExternalEvent{}, err
	}
	item.Severity = domainsystem.AlertSeverity(severity)
	if resourceType.Valid {
		value := resourceType.String
		item.ResourceType = &value
	}
	if resourceID.Valid {
		value := uint64(resourceID.Int64)
		item.ResourceID = &value
	}
	if correlationID.Valid {
		value := correlationID.String
		item.CorrelationID = &value
	}
	if requestID.Valid {
		value := requestID.String
		item.RequestID = &value
	}
	if idempotencyKey.Valid {
		value := idempotencyKey.String
		item.IdempotencyKey = &value
	}
	if sourceService.Valid {
		value := sourceService.String
		item.SourceService = &value
	}
	return item, nil
}
