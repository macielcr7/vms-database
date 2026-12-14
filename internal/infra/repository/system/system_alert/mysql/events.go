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

// The event's alert ID is immutable. Lock only the alert before updating the
// event, in the same order as the alert and recovery paths.
const lockEventAlertQuery = `
SELECT a.id
FROM system_events e JOIN system_alerts a ON a.id = e.alert_id
WHERE e.id = ? FOR UPDATE OF a
`

func (r *Repository) ListEventAcknowledgements(ctx context.Context, eventID uint64) ([]domainsystem.EventAcknowledgement, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT
  sea.id,
  sea.event_id,
  sea.alert_id,
  sea.acknowledged_by,
  u.username,
  u.full_name,
  sea.acknowledged_at,
  sea.created_at
FROM system_event_acknowledgements sea
LEFT JOIN users u ON u.id = sea.acknowledged_by
WHERE sea.event_id = ?
ORDER BY sea.acknowledged_at DESC, sea.id DESC
`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.EventAcknowledgement, 0)
	for rows.Next() {
		item, err := scanEventAcknowledgement(rows)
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

func (r *Repository) ListEvents(ctx context.Context, filter portssystem.ListEventsFilter) ([]domainsystem.Event, error) {
	query := strings.Builder{}
	query.WriteString(`
SELECT
  id, alert_id, event_type, severity, title, message, source, resource_type, resource_id,
  state, acknowledged_by, acknowledged_at, resolved_at, created_at, updated_at
FROM system_events
WHERE 1 = 1
`)
	args := make([]any, 0, 8)
	if filter.State != nil {
		query.WriteString(" AND state = ?")
		args = append(args, string(*filter.State))
	} else {
		if filter.Resolved != nil {
			if *filter.Resolved {
				query.WriteString(" AND state = 'resolved'")
			} else {
				query.WriteString(" AND state <> 'resolved'")
			}
		}
		if filter.Acknowledged != nil {
			if *filter.Acknowledged {
				query.WriteString(" AND state = 'acknowledged'")
			} else {
				query.WriteString(" AND state <> 'acknowledged'")
			}
		}
	}
	if filter.Severity != nil {
		query.WriteString(" AND severity = ?")
		args = append(args, string(*filter.Severity))
	}
	if filter.Source != nil {
		query.WriteString(" AND source = ?")
		args = append(args, *filter.Source)
	}
	if filter.EventType != nil {
		query.WriteString(" AND event_type = ?")
		args = append(args, *filter.EventType)
	}
	if filter.ResourceType != nil {
		query.WriteString(" AND resource_type = ? AND resource_id = ?")
		args = append(args, *filter.ResourceType, *filter.ResourceID)
	}
	query.WriteString(`
 ORDER BY
  CASE state
    WHEN 'new' THEN 0
    WHEN 'acknowledged' THEN 1
    ELSE 2
  END ASC,
  updated_at DESC,
  id DESC
 LIMIT ? OFFSET ?`)
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.Event, 0)
	for rows.Next() {
		item, err := scanEvent(rows)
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

func (r *Repository) AcknowledgeEvent(ctx context.Context, eventID uint64, p portssystem.AcknowledgeEventParams) (domainsystem.Event, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.Event{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var alertID uint64
	if err := tx.QueryRowContext(ctx, lockEventAlertQuery, eventID).Scan(&alertID); err != nil {
		return domainsystem.Event{}, false, mapScanError(err)
	}

	alert, updated, err := r.acknowledgeAlertTx(ctx, tx, alertID, portssystem.AcknowledgeAlertParams{
		AcknowledgedBy: p.AcknowledgedBy,
		AcknowledgedAt: p.AcknowledgedAt,
	})
	if err != nil {
		return domainsystem.Event{}, false, err
	}
	item, err := syncEventForAlertTx(ctx, tx, alert)
	if err != nil {
		return domainsystem.Event{}, false, err
	}
	if updated {
		if err := appendSystemEventAcknowledgementTx(ctx, tx, item.ID, alert.ID, p.AcknowledgedBy, p.AcknowledgedAt); err != nil {
			return domainsystem.Event{}, false, err
		}
		if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeAcknowledged); err != nil {
			return domainsystem.Event{}, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domainsystem.Event{}, false, err
	}
	return item, updated, nil
}

func (r *Repository) ResolveEvent(ctx context.Context, eventID uint64, p portssystem.ResolveEventParams) (domainsystem.Event, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.Event{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var alertID uint64
	if err := tx.QueryRowContext(ctx, lockEventAlertQuery, eventID).Scan(&alertID); err != nil {
		return domainsystem.Event{}, false, mapScanError(err)
	}

	alert, updated, err := r.resolveAlertTx(ctx, tx, alertID, portssystem.ResolveAlertParams{
		ResolvedAt: p.ResolvedAt,
	})
	if err != nil {
		return domainsystem.Event{}, false, err
	}
	item, err := syncEventForAlertTx(ctx, tx, alert)
	if err != nil {
		return domainsystem.Event{}, false, err
	}
	if updated {
		if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeResolved); err != nil {
			return domainsystem.Event{}, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domainsystem.Event{}, false, err
	}
	return item, updated, nil
}

func syncEventForAlertTx(ctx context.Context, tx *mysqldb.Tx, alert domainsystem.Alert) (domainsystem.Event, error) {
	state := domainsystem.EventStateFromAlert(alert)
	_, err := tx.ExecContext(ctx, `
INSERT INTO system_events (
  alert_id, event_type, severity, title, message, source, resource_type, resource_id,
  state, acknowledged_by, acknowledged_at, resolved_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  event_type = VALUES(event_type),
  severity = VALUES(severity),
  title = VALUES(title),
  message = VALUES(message),
  source = VALUES(source),
  resource_type = VALUES(resource_type),
  resource_id = VALUES(resource_id),
  state = VALUES(state),
  acknowledged_by = VALUES(acknowledged_by),
  acknowledged_at = VALUES(acknowledged_at),
  resolved_at = VALUES(resolved_at),
  updated_at = CURRENT_TIMESTAMP
`, alert.ID, alert.AlertType, string(alert.Severity), alert.Title, alert.Message, alert.Source,
		nullableStringValue(alert.ResourceType), nullableUint64Value(alert.ResourceID),
		string(state), nullableUint64Value(alert.AcknowledgedBy), alert.AcknowledgedAt, alert.ResolvedAt)
	if err != nil {
		return domainsystem.Event{}, err
	}

	return findEventByAlertIDTx(ctx, tx, alert.ID)
}

func findEventByAlertIDTx(ctx context.Context, tx *mysqldb.Tx, alertID uint64) (domainsystem.Event, error) {
	return scanEvent(tx.QueryRowContext(ctx, `
SELECT
  id, alert_id, event_type, severity, title, message, source, resource_type, resource_id,
  state, acknowledged_by, acknowledged_at, resolved_at, created_at, updated_at
FROM system_events
WHERE alert_id = ?
`, alertID))
}

func appendSystemEventAcknowledgementTx(ctx context.Context, tx *mysqldb.Tx, eventID uint64, alertID uint64, acknowledgedBy *uint64, acknowledgedAt time.Time) error {
	_, err := tx.ExecContext(ctx, `
INSERT INTO system_event_acknowledgements (
  event_id, alert_id, acknowledged_by, acknowledged_at
) VALUES (?, ?, ?, ?)
`, eventID, alertID, nullableUint64Value(acknowledgedBy), acknowledgedAt.UTC())
	return err
}

func scanEvent(scanner rowScanner) (domainsystem.Event, error) {
	var (
		item           domainsystem.Event
		severity       string
		resourceType   sql.NullString
		resourceID     sql.NullInt64
		state          string
		acknowledgedBy sql.NullInt64
		acknowledgedAt sql.NullTime
		resolvedAt     sql.NullTime
	)
	err := scanner.Scan(
		&item.ID,
		&item.AlertID,
		&item.EventType,
		&severity,
		&item.Title,
		&item.Message,
		&item.Source,
		&resourceType,
		&resourceID,
		&state,
		&acknowledgedBy,
		&acknowledgedAt,
		&resolvedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.Event{}, portscommon.ErrNotFound
		}
		return domainsystem.Event{}, err
	}
	item.Severity = domainsystem.AlertSeverity(severity)
	item.State = domainsystem.EventState(state)
	if resourceType.Valid {
		value := resourceType.String
		item.ResourceType = &value
	}
	if resourceID.Valid {
		value := uint64(resourceID.Int64)
		item.ResourceID = &value
	}
	if acknowledgedBy.Valid {
		value := uint64(acknowledgedBy.Int64)
		item.AcknowledgedBy = &value
	}
	if acknowledgedAt.Valid {
		value := acknowledgedAt.Time.UTC()
		item.AcknowledgedAt = &value
	}
	if resolvedAt.Valid {
		value := resolvedAt.Time.UTC()
		item.ResolvedAt = &value
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

func scanEventAcknowledgement(scanner rowScanner) (domainsystem.EventAcknowledgement, error) {
	var (
		item           domainsystem.EventAcknowledgement
		acknowledgedBy sql.NullInt64
		username       sql.NullString
		fullName       sql.NullString
	)
	err := scanner.Scan(
		&item.ID,
		&item.EventID,
		&item.AlertID,
		&acknowledgedBy,
		&username,
		&fullName,
		&item.AcknowledgedAt,
		&item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.EventAcknowledgement{}, portscommon.ErrNotFound
		}
		return domainsystem.EventAcknowledgement{}, err
	}
	if acknowledgedBy.Valid {
		value := uint64(acknowledgedBy.Int64)
		item.AcknowledgedBy = &value
	}
	if username.Valid {
		value := username.String
		item.AcknowledgedUsername = &value
	}
	if fullName.Valid {
		value := fullName.String
		item.AcknowledgedFullName = &value
	}
	return item, nil
}

var _ portssystem.SystemEventRepository = (*Repository)(nil)
