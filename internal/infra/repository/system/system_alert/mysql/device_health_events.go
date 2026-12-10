package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const insertDeviceHealthEventQuery = `
INSERT INTO system_device_health_events (
  alert_id, alert_type, event_type, state, severity, title, message, source,
  resource_type, resource_id, acknowledged_by, occurred_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP())
`

func (r *Repository) ListDeviceHealthEvents(ctx context.Context, filter portssystem.ListDeviceHealthEventsFilter) ([]domainsystem.DeviceHealthEvent, error) {
	query := strings.Builder{}
	query.WriteString(`
SELECT
  e.id, e.alert_id, e.alert_type, e.event_type, e.state, e.severity, e.title, e.message, e.source,
  e.resource_type, e.resource_id, e.acknowledged_by, e.occurred_at, a.acknowledged, a.resolved
FROM system_device_health_events e
JOIN system_alerts a ON a.id = e.alert_id
WHERE e.resource_type = ?
  AND e.resource_id = ?
`)

	args := []any{filter.ResourceType, filter.ResourceID}
	if filter.Severity != nil {
		query.WriteString(" AND e.severity = ?")
		args = append(args, string(*filter.Severity))
	}
	if filter.State != nil {
		query.WriteString(" AND e.state = ?")
		args = append(args, string(*filter.State))
	}
	if filter.EventType != nil {
		query.WriteString(" AND e.event_type = ?")
		args = append(args, string(*filter.EventType))
	}
	if filter.StartAt != nil {
		query.WriteString(" AND e.occurred_at >= ?")
		args = append(args, filter.StartAt.UTC())
	}
	if filter.EndAt != nil {
		query.WriteString(" AND e.occurred_at <= ?")
		args = append(args, filter.EndAt.UTC())
	}
	query.WriteString(" ORDER BY e.occurred_at DESC, e.id DESC LIMIT ? OFFSET ?")
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.DeviceHealthEvent, 0)
	for rows.Next() {
		item, err := scanDeviceHealthEvent(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func appendDeviceHealthEventTx(ctx context.Context, tx *mysqldb.Tx, alert domainsystem.Alert, eventType domainsystem.DeviceHealthEventType) error {
	if tx == nil || !shouldTrackDeviceHealthEvent(alert) || !eventType.IsValid() || alert.ResourceType == nil || alert.ResourceID == nil {
		return nil
	}

	_, err := tx.ExecContext(ctx, insertDeviceHealthEventQuery,
		alert.ID,
		alert.AlertType,
		string(eventType),
		string(domainsystem.DeviceHealthEventStateFromAlert(alert)),
		string(alert.Severity),
		alert.Title,
		alert.Message,
		alert.Source,
		*alert.ResourceType,
		*alert.ResourceID,
		nullableUint64Value(alert.AcknowledgedBy),
	)
	return err
}

func shouldTrackDeviceHealthEvent(alert domainsystem.Alert) bool {
	if alert.ResourceType == nil || alert.ResourceID == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(*alert.ResourceType)) {
	case "dvr", "camera":
		return true
	default:
		return false
	}
}

func scanDeviceHealthEvent(scanner rowScanner) (domainsystem.DeviceHealthEvent, error) {
	var (
		item           domainsystem.DeviceHealthEvent
		eventType      string
		state          string
		severity       string
		acknowledgedBy sql.NullInt64
		occurredAt     time.Time
	)

	if err := scanner.Scan(
		&item.ID,
		&item.AlertID,
		&item.AlertType,
		&eventType,
		&state,
		&severity,
		&item.Title,
		&item.Message,
		&item.Source,
		&item.ResourceType,
		&item.ResourceID,
		&acknowledgedBy,
		&occurredAt,
		&item.AlertAcknowledged,
		&item.AlertResolved,
	); err != nil {
		return domainsystem.DeviceHealthEvent{}, mapScanError(err)
	}

	item.EventType = domainsystem.DeviceHealthEventType(eventType)
	item.State = domainsystem.DeviceHealthEventState(state)
	item.Severity = domainsystem.AlertSeverity(severity)
	item.OccurredAt = occurredAt.UTC()
	if acknowledgedBy.Valid {
		value := uint64(acknowledgedBy.Int64)
		item.AcknowledgedBy = &value
	}

	return item, nil
}

func mapScanError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrNotFound
	}
	return err
}
