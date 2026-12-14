package mysql

import (
	"context"
	"database/sql"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// ListFleetInventory reads one bounded page under a single consistent snapshot.
// Concurrent acknowledgements cannot change the winning alert between the
// filtered count, the page and the two optional batch lookups.
func (r *Repository) ListFleetInventory(ctx context.Context, f portssystem.FleetInventoryFilter) ([]portssystem.FleetInventoryItem, uint64, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	query, args := fleetQuery(f)
	var total uint64
	if !f.SkipTotal {
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*)"+query.from+query.where, args...).Scan(&total); err != nil {
			return nil, 0, err
		}
		if f.Offset >= total {
			return nil, total, tx.Commit()
		}
	}
	statement := query.columns + query.from + query.snapshots + query.where + query.order + " LIMIT ? OFFSET ?"
	rows, err := tx.QueryContext(ctx, statement, append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]portssystem.FleetInventoryItem, 0, f.Limit)
	refs := make([]domainsystem.DeviceHealthSnapshotRef, 0, f.Limit)
	byID := make(map[uint64]int, f.Limit)
	alertIDs := make([]any, 0, f.Limit)
	captured := time.Now().UTC()
	for rows.Next() {
		var item portssystem.FleetInventoryItem
		catalog := &item.Catalog
		catalog.ResourceType, catalog.Source, catalog.CapturedAt = f.DeviceType, "catalog", captured
		var alertID, snapshotID *uint64
		var storage storageSnapshotRow
		if err := rows.Scan(&catalog.ResourceID, &catalog.Name, &catalog.Status, &item.UpdatedAt,
			&catalog.Model, &catalog.Manufacturer, &catalog.SerialNumber, &catalog.FirmwareVersion,
			&catalog.DvrID, &catalog.Channel, &catalog.RecordingEnabled, &catalog.StreamingEnabled, &catalog.ContinuousStreamEnabled,
			&alertID, &snapshotID, &catalog.ConnectivityAlertOpen, &catalog.VideoDegradationOpen,
			&storage.state, &storage.observedAt, &storage.diskCount, &storage.failedDisks, &storage.lastState, &storage.lastAt, &storage.current); err != nil {
			return nil, 0, err
		}
		if alertID != nil {
			alertIDs = append(alertIDs, *alertID)
		}
		if snapshotID != nil {
			refs = append(refs, domainsystem.DeviceHealthSnapshotRef{ResourceType: f.DeviceType, ResourceID: catalog.ResourceID})
		} else {
			catalog.Storage = storage.value()
		}
		byID[catalog.ResourceID] = len(items)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(alertIDs) > 0 {
		if err := loadFleetAlerts(ctx, tx, alertIDs, byID, items); err != nil {
			return nil, 0, err
		}
	}
	snapshots, err := getDeviceHealthSnapshots(ctx, tx, refs, 0)
	if err != nil {
		return nil, 0, err
	}
	for i := range snapshots {
		items[byID[snapshots[i].ResourceID]].LatestSnapshot = &snapshots[i]
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func loadFleetAlerts(ctx context.Context, tx *mysqldb.Tx, ids []any, byID map[uint64]int, items []portssystem.FleetInventoryItem) error {
	query := selectAlertsQuery + "WHERE id IN (?" + strings.Repeat(",?", len(ids)-1) + ")"
	rows, err := tx.QueryContext(ctx, query, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return err
		}
		if a.ResourceID != nil {
			if index, ok := byID[*a.ResourceID]; ok {
				items[index].LastAlert = &a
			}
		}
	}
	return rows.Err()
}

type inventoryQuery struct {
	columns, from, snapshots, where, order string
}

func fleetQuery(f portssystem.FleetInventoryFilter) (inventoryQuery, []any) {
	// Table aliases and literals are selected only from these two templates.
	kind, table, scope := "'dvr'", " FROM dvrs x", "x.condominium_id"
	details := "x.manufacturer, x.serial_number, x.firmware_version, NULL, NULL, NULL, NULL, NULL"
	offline, video := "'DVR_OFFLINE'", "NULL"
	storageColumns, storageJoin := storageSnapshotColumns("x"), dvrStorageSnapshotJoin("x", "ss.id IS NULL")
	if f.DeviceType == "camera" {
		kind, table, scope = "'camera'", " FROM cameras x JOIN dvrs d ON d.id = x.dvr_id", "d.condominium_id"
		details = "NULL, NULL, NULL, x.dvr_id, x.channel, x.recording_enabled, x.streaming_enabled, x.continuous_stream_enabled"
		offline = "'CAMERA_OFFLINE'"
		video = "IF(ss.id IS NULL, EXISTS(SELECT 1 FROM system_alerts v WHERE v.resource_type='camera' AND v.resource_id=x.id AND v.alert_type='VIDEO_DEGRADED' AND v.source='vms-engine' AND v.resolved=0), NULL)"
		storageColumns, storageJoin = "NULL, NULL, NULL, NULL, NULL, NULL, NULL", ""
	}
	// Apply predicates to the same alert as ListSystemAlerts(limit=1), never
	// to a different matching alert lower in the device's priority order.
	winner := "(SELECT w.id FROM system_alerts w WHERE w.resource_type=" + kind + " AND w.resource_id=x.id ORDER BY w.resolved, w.acknowledged, w.updated_at DESC, w.id DESC LIMIT 1)"
	if f.WithAlert || f.LastAlertSeverity != "" || f.LastAlertState != "" {
		table += " JOIN system_alerts a ON a.id=" + winner
		winner = "a.id"
	}
	q := inventoryQuery{
		columns: "SELECT x.id, x.name, x.status, x.updated_at, x.model, " + details + ", " + winner + ", ss.id, " +
			"IF(ss.id IS NULL, EXISTS(SELECT 1 FROM system_alerts o WHERE o.resource_type=" + kind + " AND o.resource_id=x.id AND o.alert_type=" + offline + " AND o.resolved=0), NULL), " + video + ", " + storageColumns,
		from: table, snapshots: " LEFT JOIN system_device_health_snapshots ss ON ss.resource_type=" + kind + " AND ss.resource_id=x.id" + storageJoin,
		where: " WHERE 1=1", order: " ORDER BY x.id",
	}
	var args []any
	if f.CondominiumID != 0 {
		q.where += " AND " + scope + "=?"
		args = append(args, f.CondominiumID)
	}
	if f.AttentionOnly {
		first, second := "error", "offline"
		if f.OfflineFirst {
			first, second = second, first
		}
		q.where += " AND x.status IN ('error','offline')"
		q.order = " ORDER BY (x.status='" + second + "'), x.id"
		if f.AfterID != 0 {
			if f.AfterStatus == first {
				q.where += " AND (x.status=? OR x.id>?)"
				args = append(args, second, f.AfterID)
			} else {
				q.where += " AND x.status=? AND x.id>?"
				args = append(args, second, f.AfterID)
			}
		}
	} else {
		if f.Status != "" {
			q.where += " AND x.status=?"
			args = append(args, f.Status)
		}
		if f.AfterID != 0 {
			q.where += " AND x.id>?"
			args = append(args, f.AfterID)
		}
	}
	if f.Query != "" {
		like := "%" + f.Query + "%"
		q.where += " AND (x.name COLLATE utf8mb4_unicode_ci LIKE ?"
		args = append(args, like)
		if f.DeviceType == "dvr" {
			q.where += " OR x.ip_address COLLATE utf8mb4_unicode_ci LIKE ?"
			args = append(args, like)
		}
		q.where += ")"
	}
	if f.LastAlertSeverity != "" {
		q.where += " AND a.severity=?"
		args = append(args, f.LastAlertSeverity)
	}
	switch f.LastAlertState {
	case "resolved":
		q.where += " AND a.resolved=1"
	case "acknowledged":
		q.where += " AND a.resolved=0 AND a.acknowledged=1"
	case "open":
		q.where += " AND a.resolved=0 AND a.acknowledged=0"
	}
	return q, args
}

var _ portssystem.FleetInventoryRepository = (*Repository)(nil)
