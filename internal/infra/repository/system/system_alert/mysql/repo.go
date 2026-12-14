package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("system_alert")}
}

func (r *Repository) UpsertOpen(ctx context.Context, p domainsystem.AlertUpsertParams) (domainsystem.Alert, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var id uint64
	var preserveLoginHold bool
	err = tx.QueryRowContext(ctx, `
SELECT id, `+manualLoginHold+`
FROM system_alerts a
WHERE alert_type = ?
  AND resource_type <=> ?
  AND resource_id <=> ?
  AND resolved = 0
ORDER BY id DESC
LIMIT 1
FOR UPDATE
`, p.AlertType, nullableStringValue(p.ResourceType), nullableUint64Value(p.ResourceID)).Scan(&id, &preserveLoginHold)
	switch {
	case err == nil:
		// A generic offline retry must not erase an unresolved SDK rejection.
		if preserveLoginHold {
			_, err = tx.ExecContext(ctx, "UPDATE system_alerts SET updated_at = UTC_TIMESTAMP() WHERE id = ?", id)
		} else {
			_, err = tx.ExecContext(ctx, `
UPDATE system_alerts
SET severity = ?, title = ?, message = ?, source = ?, updated_at = UTC_TIMESTAMP()
WHERE id = ?
`, string(p.Severity), p.Title, p.Message, p.Source, id)
		}
		if err != nil {
			return domainsystem.Alert{}, false, err
		}
		alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery, id))
		if err != nil {
			return domainsystem.Alert{}, false, err
		}
		if _, err := syncEventForAlertTx(ctx, tx, alert); err != nil {
			return domainsystem.Alert{}, false, err
		}
		if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeRepeated); err != nil {
			return domainsystem.Alert{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return domainsystem.Alert{}, false, err
		}
		return alert, true, nil
	case errors.Is(err, sql.ErrNoRows):
		alert, err := insertOpenAlertTx(ctx, tx, p)
		if err != nil {
			return domainsystem.Alert{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return domainsystem.Alert{}, false, err
		}
		return alert, false, nil
	default:
		return domainsystem.Alert{}, false, err
	}
}

func insertOpenAlertTx(ctx context.Context, tx *mysqldb.Tx, p domainsystem.AlertUpsertParams) (domainsystem.Alert, error) {
	result, err := tx.ExecContext(ctx, `
INSERT INTO system_alerts (
  alert_type, severity, title, message, source, resource_type, resource_id
) VALUES (?, ?, ?, ?, ?, ?, ?)
`, p.AlertType, string(p.Severity), p.Title, p.Message, p.Source, nullableStringValue(p.ResourceType), nullableUint64Value(p.ResourceID))
	if err != nil {
		return domainsystem.Alert{}, err
	}
	insertID, err := result.LastInsertId()
	if err != nil {
		return domainsystem.Alert{}, err
	}
	alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery, insertID))
	if err != nil {
		return domainsystem.Alert{}, err
	}
	if _, err := syncEventForAlertTx(ctx, tx, alert); err != nil {
		return domainsystem.Alert{}, err
	}
	if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeOpened); err != nil {
		return domainsystem.Alert{}, err
	}
	return alert, nil
}

func (r *Repository) List(ctx context.Context, filter portssystem.ListAlertsFilter) ([]domainsystem.Alert, error) {
	query := strings.Builder{}
	query.WriteString(`
SELECT
  id, alert_type, severity, title, message, source, resource_type, resource_id,
  acknowledged, acknowledged_by, acknowledged_at, resolved, resolved_at, created_at, updated_at
FROM system_alerts
WHERE 1 = 1
`)
	args := make([]any, 0, 6)
	if filter.Resolved != nil {
		query.WriteString(" AND resolved = ?")
		args = append(args, *filter.Resolved)
	}
	if filter.Acknowledged != nil {
		query.WriteString(" AND acknowledged = ?")
		args = append(args, *filter.Acknowledged)
	}
	if filter.Severity != nil {
		query.WriteString(" AND severity = ?")
		args = append(args, string(*filter.Severity))
	}
	if filter.Source != nil {
		query.WriteString(" AND source = ?")
		args = append(args, *filter.Source)
	}
	if filter.AlertType != nil {
		query.WriteString(" AND alert_type = ?")
		args = append(args, *filter.AlertType)
	}
	if filter.ResourceType != nil {
		query.WriteString(" AND resource_type = ? AND resource_id = ?")
		args = append(args, *filter.ResourceType, *filter.ResourceID)
	}
	query.WriteString(" ORDER BY resolved ASC, acknowledged ASC, updated_at DESC, id DESC LIMIT ? OFFSET ?")
	args = append(args, filter.Limit, filter.Offset)

	rows, err := r.db.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domainsystem.Alert, 0)
	for rows.Next() {
		alert, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, alert)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) Count(ctx context.Context, filter portssystem.ListAlertsFilter) (uint64, error) {
	query := strings.Builder{}
	query.WriteString(`
SELECT COUNT(*)
FROM system_alerts
WHERE 1 = 1
`)
	args := make([]any, 0, 4)
	if filter.Resolved != nil {
		query.WriteString(" AND resolved = ?")
		args = append(args, *filter.Resolved)
	}
	if filter.Acknowledged != nil {
		query.WriteString(" AND acknowledged = ?")
		args = append(args, *filter.Acknowledged)
	}
	if filter.Severity != nil {
		query.WriteString(" AND severity = ?")
		args = append(args, string(*filter.Severity))
	}
	if filter.Source != nil {
		query.WriteString(" AND source = ?")
		args = append(args, *filter.Source)
	}
	if filter.AlertType != nil {
		query.WriteString(" AND alert_type = ?")
		args = append(args, *filter.AlertType)
	}
	if filter.ResourceType != nil {
		query.WriteString(" AND resource_type = ? AND resource_id = ?")
		args = append(args, *filter.ResourceType, *filter.ResourceID)
	}

	var total int64
	if err := r.db.QueryRowContext(ctx, query.String(), args...).Scan(&total); err != nil {
		return 0, err
	}
	return uint64(total), nil
}

func (r *Repository) Acknowledge(ctx context.Context, alertID uint64, p portssystem.AcknowledgeAlertParams) (domainsystem.Alert, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	alert, updated, err := r.acknowledgeAlertTx(ctx, tx, alertID, p)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	if _, err := syncEventForAlertTx(ctx, tx, alert); err != nil {
		return domainsystem.Alert{}, false, err
	}
	if updated {
		if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeAcknowledged); err != nil {
			return domainsystem.Alert{}, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domainsystem.Alert{}, false, err
	}
	return alert, updated, nil
}

func (r *Repository) Resolve(ctx context.Context, alertID uint64, p portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	return r.resolveAndCommit(ctx, tx, alertID, p)
}

func (r *Repository) resolveAndCommit(ctx context.Context, tx *mysqldb.Tx, alertID uint64, p portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	alert, updated, err := r.resolveWithHistoryTx(ctx, tx, alertID, p)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return domainsystem.Alert{}, false, err
	}
	return alert, updated, nil
}

func (r *Repository) resolveWithHistoryTx(ctx context.Context, tx *mysqldb.Tx, alertID uint64, p portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	alert, updated, err := r.resolveAlertTx(ctx, tx, alertID, p)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	if _, err := syncEventForAlertTx(ctx, tx, alert); err != nil {
		return domainsystem.Alert{}, false, err
	}
	if updated {
		if err := appendDeviceHealthEventTx(ctx, tx, alert, domainsystem.DeviceHealthEventTypeResolved); err != nil {
			return domainsystem.Alert{}, false, err
		}
	}
	return alert, updated, nil
}

func (r *Repository) Get(ctx context.Context, alertID uint64) (domainsystem.Alert, error) {
	return r.findByID(ctx, alertID)
}

func (r *Repository) acknowledgeAlertTx(ctx context.Context, tx *mysqldb.Tx, alertID uint64, p portssystem.AcknowledgeAlertParams) (domainsystem.Alert, bool, error) {
	result, err := tx.ExecContext(ctx, `
UPDATE system_alerts
SET acknowledged = 1,
    acknowledged_by = ?,
    acknowledged_at = ?,
    updated_at = UTC_TIMESTAMP()
WHERE id = ?
  AND acknowledged = 0
`, nullableUint64Value(p.AcknowledgedBy), p.AcknowledgedAt.UTC(), alertID)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery, alertID))
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	return alert, rows > 0, nil
}

func (r *Repository) resolveAlertTx(ctx context.Context, tx *mysqldb.Tx, alertID uint64, p portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	result, err := tx.ExecContext(ctx, `
UPDATE system_alerts
SET resolved = 1,
    resolved_at = ?,
    updated_at = UTC_TIMESTAMP()
WHERE id = ?
  AND resolved = 0
`, p.ResolvedAt.UTC(), alertID)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery, alertID))
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	return alert, rows > 0, nil
}

func (r *Repository) findByID(ctx context.Context, alertID uint64) (domainsystem.Alert, error) {
	alert, err := scanAlert(r.db.QueryRowContext(ctx, selectAlertByIDQuery, alertID))
	if err != nil {
		return domainsystem.Alert{}, err
	}
	return alert, nil
}

const selectAlertsQuery = `
SELECT
  id, alert_type, severity, title, message, source, resource_type, resource_id,
  acknowledged, acknowledged_by, acknowledged_at, resolved, resolved_at, created_at, updated_at
FROM system_alerts
`

const selectAlertByIDQuery = selectAlertsQuery + "WHERE id = ?"

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAlert(scanner rowScanner) (domainsystem.Alert, error) {
	var (
		alert          domainsystem.Alert
		severity       string
		resourceType   sql.NullString
		resourceID     sql.NullInt64
		acknowledgedBy sql.NullInt64
		acknowledgedAt sql.NullTime
		resolvedAt     sql.NullTime
	)
	err := scanner.Scan(
		&alert.ID,
		&alert.AlertType,
		&severity,
		&alert.Title,
		&alert.Message,
		&alert.Source,
		&resourceType,
		&resourceID,
		&alert.Acknowledged,
		&acknowledgedBy,
		&acknowledgedAt,
		&alert.Resolved,
		&resolvedAt,
		&alert.CreatedAt,
		&alert.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.Alert{}, portscommon.ErrNotFound
		}
		return domainsystem.Alert{}, err
	}
	alert.Severity = domainsystem.AlertSeverity(severity)
	if resourceType.Valid {
		value := resourceType.String
		alert.ResourceType = &value
	}
	if resourceID.Valid {
		value := uint64(resourceID.Int64)
		alert.ResourceID = &value
	}
	if acknowledgedBy.Valid {
		value := uint64(acknowledgedBy.Int64)
		alert.AcknowledgedBy = &value
	}
	if acknowledgedAt.Valid {
		value := acknowledgedAt.Time.UTC()
		alert.AcknowledgedAt = &value
	}
	if resolvedAt.Valid {
		value := resolvedAt.Time.UTC()
		alert.ResolvedAt = &value
	}
	alert.CreatedAt = alert.CreatedAt.UTC()
	alert.UpdatedAt = alert.UpdatedAt.UTC()
	return alert, nil
}

func nullableStringValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableUint64Value(value *uint64) any {
	if value == nil {
		return nil
	}
	return *value
}

var _ portssystem.SystemAlertRepository = (*Repository)(nil)
