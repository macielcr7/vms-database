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

// ReportDeviceStorage commits the DVR observation, channel set and alert transitions atomically.
func (r *Repository) ReportDeviceStorage(ctx context.Context, report portssystem.DeviceStorageReport) (portssystem.StorageAlertChanges, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return portssystem.StorageAlertChanges{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var changes portssystem.StorageAlertChanges
	if err := r.reportStorageTx(ctx, tx, report, &changes); err != nil {
		return portssystem.StorageAlertChanges{}, err
	}
	if err := tx.Commit(); err != nil {
		return portssystem.StorageAlertChanges{}, err
	}
	return changes, nil
}

func (r *Repository) reportStorageTx(ctx context.Context, tx *mysqldb.Tx, report portssystem.DeviceStorageReport, changes *portssystem.StorageAlertChanges) error {
	// The catalog uses second-precision timestamps. Reject an observation in
	// the same second as a catalog edit because their order is ambiguous.
	at := report.Storage.ObservedAt.UTC().Truncate(time.Microsecond)
	catalogCutoff := at.Truncate(time.Second)
	var dvrUpdatedAt time.Time
	var condominiumID uint64
	dvrID := report.DvrID
	err := tx.QueryRowContext(ctx, `
SELECT updated_at, COALESCE(condominium_id, 0) FROM dvrs
WHERE id = ? AND status = 'active' AND updated_at < ?
  AND (? = 0 OR condominium_id = ?)
FOR SHARE`, dvrID, catalogCutoff, report.CondominiumID, report.CondominiumID).Scan(&dvrUpdatedAt, &condominiumID)
	if errors.Is(err, sql.ErrNoRows) {
		return portscommon.ErrNotFound
	}
	if err != nil {
		return err
	}

	// Keep the catalog stable with shared locks, compatible with the foreign
	// keys of direct media inserts. Never hold an exclusive DVR or health
	// lock while waiting for the camera locked by a reservation.
	channels, err := lockStorageChannels(ctx, tx, report, catalogCutoff)
	if err != nil {
		return err
	}
	// Serialize even concurrent first reports on the per-device health row.
	// The placeholder is replaced before commit or rolled back on error.
	if _, err := tx.ExecContext(ctx, `
INSERT INTO dvr_storage_health (dvr_id, state, observed_at, disk_count, failed_disks)
VALUES (?, 'unknown', '1970-01-01', 0, 0)
ON DUPLICATE KEY UPDATE dvr_id = VALUES(dvr_id)`, dvrID); err != nil {
		return err
	}
	var now, previous time.Time
	if err := tx.QueryRowContext(ctx, `
SELECT UTC_TIMESTAMP(6), observed_at FROM dvr_storage_health WHERE dvr_id = ? FOR UPDATE`,
		dvrID).Scan(&now, &previous); err != nil {
		return err
	}
	if at.After(now) || now.Sub(at) > 90*time.Second {
		return portscommon.ErrConflict
	}
	if !at.After(previous) {
		return nil
	}

	var conclusiveState any
	var conclusiveAt any
	if report.Storage.State != domainsystem.StorageUnknown {
		conclusiveState, conclusiveAt = report.Storage.State, at
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE dvr_storage_health SET state = ?, observed_at = ?, disk_count = ?, failed_disks = ?,
 last_conclusive_state = COALESCE(?, last_conclusive_state),
 last_conclusive_observed_at = COALESCE(?, last_conclusive_observed_at)
WHERE dvr_id = ?`,
		report.Storage.State, at, report.Storage.DiskCount, report.Storage.FailedDisks, conclusiveState, conclusiveAt, dvrID); err != nil {
		return err
	}
	if err := replaceStorageChannels(ctx, tx, dvrID, at, channels); err != nil {
		return err
	}
	if err := r.observeStorageAlerts(ctx, tx, dvrID, dvrUpdatedAt, report.Storage, channels, at, now, changes); err != nil {
		return err
	}
	return r.syncStorageIncident(ctx, tx, dvrID, condominiumID, now)
}

type boundStorageChannel struct {
	domainsystem.StorageChannel
	cameraID         uint64
	cameraUpdatedAt  time.Time
	recordingEnabled bool
}

func lockStorageChannels(ctx context.Context, tx *mysqldb.Tx, report portssystem.DeviceStorageReport, cutoff time.Time) ([]boundStorageChannel, error) {
	if len(report.Channels) == 0 {
		return nil, nil
	}
	args := make([]any, 0, 2+len(report.Channels))
	args = append(args, report.DvrID, cutoff)
	byChannel := make(map[uint32]domainsystem.StorageChannel, len(report.Channels))
	for _, sample := range report.Channels {
		args = append(args, sample.Channel)
		byChannel[sample.Channel] = sample
	}
	rows, err := tx.QueryContext(ctx, `
SELECT id, channel, updated_at, COALESCE(recording_enabled, 0) FROM cameras
WHERE dvr_id = ? AND updated_at < ? AND status = 'active' AND channel IN (?`+
		strings.Repeat(", ?", len(report.Channels)-1)+") ORDER BY channel FOR SHARE", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	channels := make([]boundStorageChannel, 0, len(report.Channels))
	for rows.Next() {
		var binding boundStorageChannel
		var channel uint32
		if err := rows.Scan(&binding.cameraID, &channel, &binding.cameraUpdatedAt, &binding.recordingEnabled); err != nil {
			return nil, err
		}
		binding.StorageChannel = byChannel[channel]
		channels = append(channels, binding)
	}
	return channels, rows.Err()
}

func replaceStorageChannels(ctx context.Context, tx *mysqldb.Tx, dvrID uint64, at time.Time, channels []boundStorageChannel) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM dvr_storage_channels WHERE dvr_id = ?", dvrID); err != nil {
		return err
	}
	if len(channels) == 0 {
		return nil
	}
	args := make([]any, 0, 6*len(channels))
	for _, channel := range channels {
		args = append(args, dvrID, channel.Channel, channel.cameraID, at, channel.Recording, channel.Expected)
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO dvr_storage_channels (dvr_id, channel, camera_id, observed_at, recording, expected)
VALUES (?, ?, ?, ?, ?, ?)`+strings.Repeat(", (?, ?, ?, ?, ?, ?)", len(channels)-1), args...)
	return err
}

// Catalog changes invalidate counters, never the automatic recovery veto.
func storageSnapshotColumns(alias string) string {
	return "sh.state, sh.observed_at, sh.disk_count, sh.failed_disks, sh.last_conclusive_state, sh.last_conclusive_observed_at, sh.observed_at >= " + alias + ".updated_at + INTERVAL 1 SECOND"
}

func dvrStorageSnapshotJoin(dvrAlias, condition string) string {
	return " LEFT JOIN dvr_storage_health sh ON sh.dvr_id = " + dvrAlias + ".id AND " + condition +
		" AND " + dvrAlias + ".status = 'active'"
}

type storageSnapshotRow struct {
	state                  sql.NullString
	observedAt             sql.NullTime
	diskCount, failedDisks sql.NullInt64
	lastState              sql.NullString
	lastAt                 sql.NullTime
	current                sql.NullBool
}

func (s storageSnapshotRow) value() *domainsystem.DeviceStorage {
	if !s.observedAt.Valid {
		return nil
	}
	blocked := s.lastState.String == domainsystem.StorageMissing || s.lastState.String == domainsystem.StorageUnavailable
	if !s.current.Bool {
		if !blocked {
			return nil
		}
		s.state.String = domainsystem.StorageUnknown
		s.diskCount.Int64, s.failedDisks.Int64 = 0, 0
	}
	return &domainsystem.DeviceStorage{
		LastConclusiveState: s.lastState.String, LastConclusiveObservedAt: s.lastAt.Time.UTC(), RecoveryBlocked: blocked,
		State: s.state.String, ObservedAt: s.observedAt.Time.UTC(),
		DiskCount: uint32(s.diskCount.Int64), FailedDisks: uint32(s.failedDisks.Int64),
	}
}

var _ portssystem.DeviceStorageRepository = (*Repository)(nil)
