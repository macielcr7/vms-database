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

// Reserve room for all recent events while fetching whole sets of historical members.
const maxStorageIncidentMembers = 6000
const storageIncidentSyndicRoleID = 4

const selectStorageIncidents = `
SELECT i.id, i.dvr_id, i.condominium_id, COALESCE(d.name, ''), COALESCE(cond.name, ''),
       i.opened_at, i.recovered_at, i.closed_at, COALESCE(i.owner_id, 0), COALESCE(u.full_name, ''),
       i.due_at, i.muted_until, i.revision
FROM storage_incidents i
LEFT JOIN dvrs d ON d.id = i.dvr_id AND COALESCE(d.condominium_id, 0) = i.condominium_id
LEFT JOIN condominiums cond ON cond.id = i.condominium_id
LEFT JOIN users u ON u.id = i.owner_id AND (u.condominium_id IS NULL OR u.condominium_id = i.condominium_id)
`

func (r *Repository) ListStorageIncidents(ctx context.Context, in portssystem.StorageIncidentList) ([]domainsystem.StorageIncident, bool, error) {
	var items []domainsystem.StorageIncident
	var hasMore bool
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := authorizeStorageIncidentActor(ctx, tx, in.Scope, false); err != nil {
			return err
		}
		var err error
		items, hasMore, err = queryStorageIncidents(ctx, tx, in)
		if err != nil {
			return err
		}
		return attachStorageIncidentDetails(ctx, tx, items)
	})
	if err != nil {
		return nil, false, err
	}
	return items, hasMore, nil
}

func (r *Repository) UpdateStorageIncident(ctx context.Context, in portssystem.StorageIncidentUpdate) (domainsystem.StorageIncident, error) {
	var result domainsystem.StorageIncident
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		if err := authorizeStorageIncidentActor(ctx, tx, in.Scope, true); err != nil {
			return err
		}
		current, now, err := lockStorageIncident(ctx, tx, in)
		if err != nil {
			return err
		}
		if current.Revision != in.Revision {
			return portscommon.ErrConflict
		}
		if err := current.Apply(in.Action, in.Scope.ActorID, now, in.DueAt, in.MutedUntil); err != nil {
			return err
		}
		if err := saveStorageIncidentUpdate(ctx, tx, current, in, now); err != nil {
			return err
		}
		items, _, err := queryStorageIncidents(ctx, tx, portssystem.StorageIncidentList{
			Scope: in.Scope, IncidentID: in.IncidentID, IncludeResolved: true, Limit: 1,
		})
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return portscommon.ErrNotFound
		}
		if err := attachStorageIncidentDetails(ctx, tx, items); err != nil {
			return err
		}
		result = items[0]
		return nil
	})
	if err != nil {
		return domainsystem.StorageIncident{}, err
	}
	return result, nil
}

func authorizeStorageIncidentActor(ctx context.Context, tx *mysqldb.Tx, scope portssystem.StorageIncidentScope, lock bool) error {
	query := "SELECT role_id, COALESCE(condominium_id, 0) FROM users WHERE id = ? AND status = 'active'"
	if lock {
		query += " FOR SHARE"
	}
	var roleID, condominiumID uint64
	err := tx.QueryRowContext(ctx, query, scope.ActorID).Scan(&roleID, &condominiumID)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrForbidden
	}
	if err != nil {
		return err
	}
	if (condominiumID != 0 && scope.CondominiumID != condominiumID) || (roleID == storageIncidentSyndicRoleID && condominiumID == 0) {
		return portscommon.ErrForbidden
	}
	return nil
}

func lockStorageIncident(ctx context.Context, tx *mysqldb.Tx, in portssystem.StorageIncidentUpdate) (domainsystem.StorageIncident, time.Time, error) {
	var item domainsystem.StorageIncident
	var recovered, closed, due, muted sql.NullTime
	var now time.Time
	err := tx.QueryRowContext(ctx, `
SELECT id, recovered_at, closed_at, COALESCE(owner_id, 0), due_at, muted_until, revision, UTC_TIMESTAMP(6)
FROM storage_incidents
WHERE id = ? AND (? = 0 OR condominium_id = ?)
FOR UPDATE
`, in.IncidentID, in.Scope.CondominiumID, in.Scope.CondominiumID).
		Scan(&item.ID, &recovered, &closed, &item.OwnerID, &due, &muted, &item.Revision, &now)
	if errors.Is(err, sql.ErrNoRows) {
		return item, time.Time{}, portscommon.ErrNotFound
	}
	item.RecoveredAt = recovered.Time
	item.ClosedAt = closed.Time
	item.DueAt = due.Time
	item.MutedUntil = muted.Time
	return item, now.UTC(), err
}

func saveStorageIncidentUpdate(ctx context.Context, tx *mysqldb.Tx, current domainsystem.StorageIncident, in portssystem.StorageIncidentUpdate, now time.Time) error {
	result, err := tx.ExecContext(ctx, `
UPDATE storage_incidents
SET owner_id = NULLIF(?, 0), due_at = ?, muted_until = ?, closed_at = ?, revision = revision + 1
WHERE id = ? AND revision = ?
`, current.OwnerID, storageIncidentNullableTime(current.DueAt), storageIncidentNullableTime(current.MutedUntil),
		storageIncidentNullableTime(current.ClosedAt), current.ID, in.Revision)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed != 1 {
		return portscommon.ErrConflict
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO storage_incident_events (incident_id, actor_id, action, comment, created_at, notification)
VALUES (?, ?, ?, ?, ?, FALSE)
`, current.ID, in.Scope.ActorID, in.Action, in.Comment, now)
	return err
}

func storageIncidentNullableTime(value time.Time) sql.NullTime {
	return sql.NullTime{Time: value.UTC(), Valid: !value.IsZero()}
}

func queryStorageIncidents(ctx context.Context, tx *mysqldb.Tx, in portssystem.StorageIncidentList) ([]domainsystem.StorageIncident, bool, error) {
	rows, err := tx.QueryContext(ctx, selectStorageIncidents+`
WHERE (? = 0 OR i.condominium_id = ?) AND (? = 0 OR i.id = ?) AND (? OR i.closed_at IS NULL)
ORDER BY i.id DESC LIMIT ? OFFSET ?
`, in.Scope.CondominiumID, in.Scope.CondominiumID, in.IncidentID, in.IncidentID, in.IncludeResolved, in.Limit+1, in.Offset)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	items := make([]domainsystem.StorageIncident, 0, in.Limit)
	for rows.Next() {
		if len(items) == int(in.Limit) {
			return items, true, nil
		}
		var item domainsystem.StorageIncident
		var recovered, closed, due, muted sql.NullTime
		if err := rows.Scan(&item.ID, &item.DVRID, &item.CondominiumID, &item.DVRName, &item.CondominiumName,
			&item.OpenedAt, &recovered, &closed, &item.OwnerID, &item.OwnerName, &due, &muted, &item.Revision); err != nil {
			return nil, false, err
		}
		item.RecoveredAt, item.ClosedAt = recovered.Time, closed.Time
		item.DueAt, item.MutedUntil = due.Time, muted.Time
		items = append(items, item)
	}
	return items, false, rows.Err()
}

func attachStorageIncidentDetails(ctx context.Context, tx *mysqldb.Tx, items []domainsystem.StorageIncident) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]any, 0, len(items))
	byID := make(map[uint64]*domainsystem.StorageIncident, len(items))
	for index := range items {
		item := &items[index]
		ids = append(ids, item.ID)
		byID[item.ID] = item
	}
	placeholders := strings.Repeat("?,", len(ids)-1) + "?"
	if err := loadIncidentPageMembers(ctx, tx, placeholders, ids, byID); err != nil {
		return err
	}
	return loadStorageIncidentEvents(ctx, tx, placeholders, ids, byID)
}

func loadIncidentPageMembers(ctx context.Context, tx *mysqldb.Tx, placeholders string, ids []any, items map[uint64]*domainsystem.StorageIncident) error {
	rows, err := tx.QueryContext(ctx, `
SELECT m.incident_id, m.alert_id, COALESCE(c.id, 0), m.channel, COALESCE(c.name, ''), m.started_at, m.ended_at
FROM storage_incident_members m
JOIN storage_incidents i ON i.id = m.incident_id
LEFT JOIN dvrs d ON d.id = i.dvr_id AND COALESCE(d.condominium_id, 0) = i.condominium_id
LEFT JOIN cameras c ON c.id = m.camera_id AND c.dvr_id = d.id AND c.channel = m.channel
WHERE m.incident_id IN (`+placeholders+`)
ORDER BY m.incident_id, m.channel, m.alert_id
LIMIT ?
`, append(ids, maxStorageIncidentMembers+1)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		count++
		if count > maxStorageIncidentMembers {
			return portssystem.ErrStorageIncidentDetailsLimit
		}
		var incidentID uint64
		var member domainsystem.StorageIncidentMember
		var ended sql.NullTime
		if err := rows.Scan(&incidentID, &member.AlertID, &member.CameraID, &member.Channel, &member.CameraName, &member.StartedAt, &ended); err != nil {
			return err
		}
		member.EndedAt = ended.Time
		items[incidentID].Members = append(items[incidentID].Members, member)
	}
	return rows.Err()
}

func loadStorageIncidentEvents(ctx context.Context, tx *mysqldb.Tx, placeholders string, ids []any, items map[uint64]*domainsystem.StorageIncident) error {
	rows, err := tx.QueryContext(ctx, `
SELECT i.id, e.id, e.actor_id, e.action, e.comment, e.created_at, e.notification
FROM storage_incidents i
JOIN LATERAL (
    SELECT id, actor_id, action, comment, created_at, notification
    FROM storage_incident_events
    WHERE incident_id = i.id
    ORDER BY id DESC LIMIT 20
) AS e ON TRUE
WHERE i.id IN (`+placeholders+`)
ORDER BY i.id, e.id DESC
`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var incidentID uint64
		var event domainsystem.StorageIncidentEvent
		if err := rows.Scan(&incidentID, &event.ID, &event.ActorID, &event.Action, &event.Comment, &event.CreatedAt, &event.Notification); err != nil {
			return err
		}
		items[incidentID].Events = append(items[incidentID].Events, event)
	}
	return rows.Err()
}
