package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// ResolveRecoveredConversion locks the alert and the winning media row together.
// Alerts may be repeated in place. Require a strict ordering of their last
// update against both the converter's completion and the DB's cleanup time.
// Ambiguous same-second failures remain open for manual review.
func (r *Repository) ResolveRecoveredConversion(ctx context.Context, recovery portssystem.ConversionRecovery) (domainsystem.Alert, bool, error) {
	var table string
	switch recovery.ResourceType {
	case "recording":
		table = "recordings"
	case "replay":
		table = "replay_sessions"
	default:
		return domainsystem.Alert{}, false, fmt.Errorf("invalid conversion recovery resource")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	var alertID uint64
	var resolvedAt time.Time
	err = tx.QueryRowContext(ctx, `
SELECT a.id, UTC_TIMESTAMP()
FROM system_alerts a
JOIN `+table+` m ON m.id = a.resource_id
LEFT JOIN system_alerts repair ON repair.resource_type = a.resource_type
    AND repair.resource_id = a.resource_id AND repair.source = 'vms-convert'
    AND repair.alert_type IN ('MEDIA_MISSING', 'STORAGE_WARNING') AND repair.resolved = 0
WHERE a.resource_type = ? AND a.resource_id = ?
  AND a.alert_type = 'CONVERSION_FAILED' AND a.source = 'vms-convert' AND a.resolved = 0
  AND m.status = 'completed' AND m.conversion_status = 'completed'
  AND m.conversion_generation = ? AND m.original_deleted = 1
  AND m.mp4_file_path <> '' AND m.mp4_file_size > 0 AND m.mp4_duration_seconds > 0
  AND a.updated_at < m.conversion_completed_at AND a.updated_at < m.updated_at
  AND repair.id IS NULL
ORDER BY a.id DESC
LIMIT 1 FOR UPDATE
`, recovery.ResourceType, recovery.ResourceID, recovery.Generation).Scan(&alertID, &resolvedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domainsystem.Alert{}, false, nil
	}
	if err != nil {
		return domainsystem.Alert{}, false, err
	}
	return r.resolveAndCommit(ctx, tx, alertID, portssystem.ResolveAlertParams{ResolvedAt: resolvedAt})
}
