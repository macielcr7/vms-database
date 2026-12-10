package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

func (r *Repository) FindNotificationState(ctx context.Context, alertID uint64, channel string) (domainsystem.AlertNotificationState, bool, error) {
	state, err := scanNotificationState(r.db.QueryRowContext(ctx, `
SELECT
  alert_id, channel, last_notified_severity, last_notified_at, notification_count, remote_resource_id, remote_resource_url, created_at, updated_at
FROM system_alert_notification_states
WHERE alert_id = ? AND channel = ?
`, alertID, channel))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domainsystem.AlertNotificationState{}, false, nil
		}
		return domainsystem.AlertNotificationState{}, false, err
	}
	return state, true, nil
}

func (r *Repository) UpsertNotificationState(ctx context.Context, p domainsystem.AlertNotificationStateUpsertParams) (domainsystem.AlertNotificationState, error) {
	result, err := r.db.ExecContext(ctx, `
INSERT INTO system_alert_notification_states (
  alert_id, channel, last_notified_severity, last_notified_at, notification_count
) VALUES (?, ?, ?, ?, 1)
ON DUPLICATE KEY UPDATE
  last_notified_severity = VALUES(last_notified_severity),
  last_notified_at = VALUES(last_notified_at),
  notification_count = notification_count + 1,
  updated_at = UTC_TIMESTAMP()
`, p.AlertID, p.Channel, string(p.Severity), p.NotifiedAt.UTC())
	if err != nil {
		return domainsystem.AlertNotificationState{}, err
	}
	_ = result
	state, _, err := r.FindNotificationState(ctx, p.AlertID, p.Channel)
	if err != nil {
		return domainsystem.AlertNotificationState{}, err
	}
	return state, nil
}

func (r *Repository) SetNotificationStateRemoteResource(ctx context.Context, p domainsystem.AlertNotificationStateRemoteResourceParams) (domainsystem.AlertNotificationState, bool, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE system_alert_notification_states
SET remote_resource_id = ?,
    remote_resource_url = CASE
        WHEN ? = '' THEN remote_resource_url
        ELSE ?
    END,
    updated_at = UTC_TIMESTAMP()
WHERE alert_id = ?
  AND channel = ?
`, p.RemoteResourceID, p.RemoteResourceURL, p.RemoteResourceURL, p.AlertID, p.Channel)
	if err != nil {
		return domainsystem.AlertNotificationState{}, false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domainsystem.AlertNotificationState{}, false, err
	}
	if rows == 0 {
		return domainsystem.AlertNotificationState{}, false, nil
	}
	state, found, err := r.FindNotificationState(ctx, p.AlertID, p.Channel)
	if err != nil {
		return domainsystem.AlertNotificationState{}, false, err
	}
	return state, found, nil
}

func scanNotificationState(scanner rowScanner) (domainsystem.AlertNotificationState, error) {
	var (
		state             domainsystem.AlertNotificationState
		severity          string
		remoteResourceID  sql.NullString
		remoteResourceURL sql.NullString
	)
	if err := scanner.Scan(
		&state.AlertID,
		&state.Channel,
		&severity,
		&state.LastNotifiedAt,
		&state.NotificationCount,
		&remoteResourceID,
		&remoteResourceURL,
		&state.CreatedAt,
		&state.UpdatedAt,
	); err != nil {
		return domainsystem.AlertNotificationState{}, err
	}
	state.LastNotifiedSeverity = domainsystem.AlertSeverity(severity)
	state.LastNotifiedAt = state.LastNotifiedAt.UTC()
	state.CreatedAt = state.CreatedAt.UTC()
	state.UpdatedAt = state.UpdatedAt.UTC()
	if remoteResourceID.Valid {
		value := strings.TrimSpace(remoteResourceID.String)
		if value != "" {
			state.RemoteResourceID = &value
		}
	}
	if remoteResourceURL.Valid {
		value := strings.TrimSpace(remoteResourceURL.String)
		if value != "" {
			state.RemoteResourceURL = &value
		}
	}
	return state, nil
}
