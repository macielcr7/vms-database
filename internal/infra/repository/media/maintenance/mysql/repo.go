package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const (
	// ConversionLeaseExpiresAtSQL starts a worker lease on the database clock.
	ConversionLeaseExpiresAtSQL = "TIMESTAMPADD(MINUTE, 15, CURRENT_TIMESTAMP(6))"
	// EffectiveConversionLeaseSQL covers legacy rows without a persisted lease.
	EffectiveConversionLeaseSQL = "COALESCE(conversion_lease_expires_at, TIMESTAMPADD(MINUTE, 15, COALESCE(updated_at, created_at)))"

	conversionDue          = "(conversion_reconcile_at IS NULL OR conversion_reconcile_at <= CURRENT_TIMESTAMP(6))"
	conversionLeaseExpired = EffectiveConversionLeaseSQL + " <= CURRENT_TIMESTAMP(6)"
	retentionAvailable     = "(retention_lease_expires_at IS NULL OR retention_lease_expires_at <= CURRENT_TIMESTAMP(6))"
	retentionTerminal      = "(status IN ('completed', 'failed') AND (conversion_status IN ('completed', 'failed', 'skipped') OR (status = 'failed' AND conversion_status = 'pending')))"
)

type Repository struct {
	db *mysqldb.DB
}

func New(db *mysqldb.DB) *Repository {
	return &Repository{db: db.WithRepository("media_maintenance")}
}

func (r *Repository) ListConversionReconcileCandidates(ctx context.Context, kind portsmedia.MaintenanceKind, options portsmedia.ConversionReconcileOptions, afterID uint64, limit uint32) (portsmedia.MaintenancePage[portsmedia.ConversionReconcileCandidate], error) {
	var page portsmedia.MaintenancePage[portsmedia.ConversionReconcileCandidate]
	table, err := mediaTable(kind)
	if err != nil {
		return page, err
	}
	states := "conversion_status = 'queued' OR (conversion_status = 'converting' AND " + conversionLeaseExpired + ")"
	if options.IncludePending {
		states += " OR conversion_status = 'pending'"
	}
	var filterArgs []any
	if options.IncludeCompletedCleanup {
		states += " OR (" + completedCleanupPending(table) + ")"
		filterArgs = append(filterArgs, string(kind))
	}
	eligible := "status = 'completed' AND retention_attempt = 0 AND (" + states + ")"
	if afterID == 0 {
		if err := r.db.QueryRowContext(ctx, "SELECT COALESCE(GREATEST(TIMESTAMPDIFF(SECOND, MIN(created_at), CURRENT_TIMESTAMP), 0), 0) FROM "+table+
			" WHERE "+eligible, filterArgs...).Scan(&page.OldestBacklogAgeSeconds); err != nil {
			return page, err
		}
	}
	args := append([]any{afterID}, filterArgs...)
	args = append(args, min(limit, portsmedia.MaxMediaMaintenancePageSize))
	rows, err := r.db.QueryContext(ctx,
		"SELECT id, conversion_status, conversion_generation, conversion_started_at, conversion_lease_expires_at, COALESCE(file_path, ''), COALESCE(mp4_file_path, ''), source_frame_rate"+
			" FROM "+table+" WHERE id > ? AND "+eligible+" AND "+conversionDue+
			" ORDER BY id LIMIT ?", args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()

	for rows.Next() {
		var item portsmedia.ConversionReconcileCandidate
		var startedAt, expiresAt sql.NullTime
		if err := rows.Scan(
			&item.Observation.MediaID, &item.Observation.Status, &item.Observation.Generation,
			&startedAt, &expiresAt, &item.SourceFilePath, &item.TargetFilePath, &item.SourceFrameRate,
		); err != nil {
			return page, err
		}
		item.Observation.StartedAt = startedAt.Time.UTC()
		item.Observation.LeaseExpiresAt = expiresAt.Time.UTC()
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}

func (r *Repository) PrepareConversionReconcile(ctx context.Context, kind portsmedia.MaintenanceKind, observed portsmedia.ConversionObservation, queue bool) (uint64, bool, error) {
	table, err := mediaTable(kind)
	if err != nil {
		return 0, false, err
	}

	set := "conversion_reconcile_at = TIMESTAMPADD(MINUTE, 30, CURRENT_TIMESTAMP(6)), updated_at = updated_at"
	generation := observed.Generation
	if queue {
		set = "conversion_reconcile_at = TIMESTAMPADD(MINUTE, 5, CURRENT_TIMESTAMP(6))"
		if observed.Status == "completed" {
			set += ", updated_at = updated_at"
		} else {
			set += ", conversion_status = 'queued'"
		}
		if observed.Status == "converting" {
			set += ", conversion_generation = conversion_generation + 1, conversion_started_at = NULL, conversion_lease_expires_at = NULL"
			generation++
		}
	}

	where := " WHERE id = ? AND status = 'completed' AND retention_attempt = 0 AND conversion_status = ? AND conversion_generation = ? AND " + conversionDue
	args := []any{observed.MediaID, observed.Status, observed.Generation}
	switch observed.Status {
	case "pending", "queued":
	case "completed":
		where += " AND " + completedCleanupPending(table)
		args = append(args, string(kind))
	case "converting":
		where += " AND conversion_started_at <=> ? AND conversion_lease_expires_at <=> ? AND " + conversionLeaseExpired
		args = append(args, nullableTime(observed.StartedAt), nullableTime(observed.LeaseExpiresAt))
	default:
		return 0, false, fmt.Errorf("invalid observed conversion status %q", observed.Status)
	}

	res, err := r.db.ExecContext(ctx, "UPDATE "+table+" SET "+set+where, args...)
	applied, err := affected(res, err)
	return generation, applied, err
}

func completedCleanupPending(table string) string {
	return `conversion_status = 'completed'
		AND (original_deleted = 0 OR original_deleted IS NULL)
		AND TRIM(file_path) <> ''
		AND ` + noActiveRepairSQL(table)
}

func noActiveRepairSQL(table string) string {
	return `NOT EXISTS (
			SELECT 1 FROM system_alerts AS repair
			WHERE repair.resource_type = ? AND repair.resource_id = ` + table + `.id
				AND repair.source = 'vms-convert'
				AND repair.title = 'Converted media requires repair'
				AND repair.alert_type IN ('MEDIA_MISSING', 'STORAGE_WARNING')
				AND repair.resolved = 0
		)`
}

// RetentionAllowedSQL takes a trusted table name or alias and binds one media
// kind. Convert publishes the MP4 before it records a repair alert or confirms
// DAV cleanup. Never give retention the files between those two writes, even
// for a zero-day policy. Legacy generation zero and already reserved removals
// have no pending generation to finalize, but must still honor open repairs.
func RetentionAllowedSQL(table string) string {
	return `(` + table + `.conversion_status <> 'completed' OR (
		(` + table + `.conversion_generation = 0 OR ` + table + `.original_deleted = 1 OR ` + table + `.retention_attempt > 0)
		AND ` + noActiveRepairSQL(table) + `))`
}

func (r *Repository) ListRetentionCandidates(ctx context.Context, kind portsmedia.MaintenanceKind, defaultRetentionDays uint32, after portsmedia.RetentionCursor, limit uint32) (portsmedia.MaintenancePage[portsmedia.RetentionCandidate], error) {
	var page portsmedia.MaintenancePage[portsmedia.RetentionCandidate]
	table, err := mediaTable(kind)
	if err != nil {
		return page, err
	}
	scans := retentionScans(kind, defaultRetentionDays)
	for i := range scans {
		scans[i].where += " AND " + RetentionAllowedSQL(table)
		scans[i].args = append(scans[i].args, string(kind))
	}
	if after.MediaID == 0 {
		query, args := retentionBacklogQuery(table, kind, defaultRetentionDays, scans)
		if err := r.db.QueryRowContext(ctx, query, args...).Scan(&page.OldestBacklogAgeSeconds); err != nil {
			return page, err
		}
	}
	query, args := retentionPageQuery(table, kind, defaultRetentionDays, scans, after, min(limit, portsmedia.MaxMediaMaintenancePageSize))
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()

	for rows.Next() {
		var item portsmedia.RetentionCandidate
		if err := rows.Scan(&item.MediaID, &item.ConversionStatus, &item.ConversionGeneration, &item.Attempt, &item.ReadyAtUnixSeconds); err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}

func (r *Repository) ReserveRetention(ctx context.Context, kind portsmedia.MaintenanceKind, defaultRetentionDays uint32, observed portsmedia.RetentionCandidate) (portsmedia.RetentionReservation, error) {
	table, err := mediaTable(kind)
	if err != nil {
		return portsmedia.RetentionReservation{}, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return portsmedia.RetentionReservation{}, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		"UPDATE "+table+" SET retention_attempt = retention_attempt + 1, retention_lease_expires_at = TIMESTAMPADD(MINUTE, 1, CURRENT_TIMESTAMP(6))"+
			" WHERE id = ? AND conversion_status = ? AND conversion_generation = ? AND retention_attempt = ?"+
			" AND "+retentionAvailable+" AND "+retentionEligibility(kind)+" AND "+RetentionAllowedSQL(table),
		observed.MediaID, observed.ConversionStatus, observed.ConversionGeneration, observed.Attempt, defaultRetentionDays, string(kind))
	applied, err := affected(res, err)
	if err != nil || !applied {
		return portsmedia.RetentionReservation{}, err
	}
	var reserved portsmedia.RetentionReservation
	if err := tx.QueryRowContext(ctx,
		"SELECT retention_attempt, COALESCE(file_path, ''), COALESCE(mp4_file_path, '') FROM "+table+" WHERE id = ?",
		observed.MediaID).Scan(&reserved.Attempt, &reserved.OriginalFilePath, &reserved.Mp4FilePath); err != nil {
		return portsmedia.RetentionReservation{}, err
	}
	if err := tx.Commit(); err != nil {
		return portsmedia.RetentionReservation{}, err
	}
	return reserved, nil
}

func (r *Repository) FinishRetention(ctx context.Context, kind portsmedia.MaintenanceKind, mediaID uint64, attempt uint64) (bool, error) {
	table, err := mediaTable(kind)
	if err != nil {
		return false, err
	}
	return affected(r.db.ExecContext(ctx, "DELETE FROM "+table+
		" WHERE id = ? AND retention_attempt = ? AND retention_lease_expires_at > CURRENT_TIMESTAMP(6) AND "+RetentionAllowedSQL(table),
		mediaID, attempt, string(kind)))
}

func mediaTable(kind portsmedia.MaintenanceKind) (string, error) {
	switch kind {
	case portsmedia.MaintenanceRecording:
		return "recordings", nil
	case portsmedia.MaintenanceReplay:
		return "replay_sessions", nil
	default:
		return "", fmt.Errorf("invalid media kind %q", kind)
	}
}

func retentionEligibility(kind portsmedia.MaintenanceKind) string {
	return "(retention_attempt > 0 OR (" + retentionTerminal + " AND " + retentionAge(kind) + " >= 0))"
}

// The cutoff compares an absolute instant to a TIMESTAMP. Use UTC for only
// these scans so daylight saving transitions cannot exclude an eligible row.
const retentionScanTimeZone = "/*+ SET_VAR(time_zone='+00:00') */"

type retentionScan struct {
	where string
	args  []any
}

func retentionScans(kind portsmedia.MaintenanceKind, defaultDays uint32) []retentionScan {
	const unreserved = "retention_attempt = 0 AND "
	exactEligibility := retentionTerminal + " AND " + retentionAge(kind) + " >= 0"
	// Replays use one policy. A zero default for recordings already makes
	// the common cutoff the current time, so use the same single scan.
	if kind == portsmedia.MaintenanceReplay || defaultDays == 0 {
		return []retentionScan{{
			where: "(retention_attempt > 0 OR (" + unreserved + retentionCreatedBefore("?") + " AND " + exactEligibility + "))",
			args:  []any{defaultDays, defaultDays},
		}}
	}

	// Isolate zero-day policies. The positive cutoff shares the statement's
	// snapshot with the rows evaluated against it.
	const minPositiveDays = "(SELECT MIN(retention_days) FROM recordings WHERE retention_days > 0)"
	const positivePolicy = "(retention_days IS NULL OR retention_days > 0)"
	const positiveCutoff = "COALESCE(LEAST(?, " + minPositiveDays + "), ?)"
	return []retentionScan{
		{where: "retention_attempt > 0"},
		{where: unreserved + "retention_days = 0 AND " + exactEligibility, args: []any{defaultDays}},
		{
			where: unreserved + positivePolicy + " AND " + retentionCreatedBefore(positiveCutoff) + " AND " + exactEligibility,
			args:  []any{defaultDays, defaultDays, defaultDays},
		},
	}
}

func retentionCreatedBefore(days string) string {
	// Clamp the coarse bound to a valid TIMESTAMP when the policy predates
	// the epoch. The exact age check still handles such policies and zero dates.
	cutoff := "FROM_UNIXTIME(GREATEST(CAST(UNIX_TIMESTAMP() AS SIGNED) - CAST(" + days + " AS SIGNED) * 86400, 1))"
	// Sessions that ignore SET_VAR still apply the exact age check.
	return "(@@session.time_zone <> '+00:00' OR created_at <= " + cutoff + ")"
}

func retentionBacklogQuery(table string, kind portsmedia.MaintenanceKind, defaultDays uint32, scans []retentionScan) (string, []any) {
	maximumAge := "MAX(" + retentionAge(kind) + ")"
	if len(scans) == 1 {
		return "SELECT " + retentionScanTimeZone + " COALESCE(GREATEST(" + maximumAge + ", 0), 0) FROM " + table +
			" WHERE " + scans[0].where, append([]any{defaultDays}, scans[0].args...)
	}
	parts := make([]string, 0, len(scans))
	var args []any
	for _, scan := range scans {
		parts = append(parts, "SELECT "+maximumAge+" AS age FROM "+table+" WHERE "+scan.where)
		args = append(args, defaultDays)
		args = append(args, scan.args...)
	}
	return "SELECT " + retentionScanTimeZone + " COALESCE(GREATEST(MAX(age), 0), 0) FROM (" +
		strings.Join(parts, " UNION ALL ") + ") AS ages", args
}

func retentionPageQuery(table string, kind portsmedia.MaintenanceKind, defaultDays uint32, scans []retentionScan, after portsmedia.RetentionCursor, limit uint32) (string, []any) {
	const fields = "id, conversion_status, conversion_generation, retention_attempt"
	const page = ") AS candidates WHERE (ready_at > ? OR (ready_at = ? AND id > ?)) ORDER BY ready_at, id LIMIT ?"
	// Retried removals become ready when their last reservation expires.
	readyAt := "CASE WHEN retention_attempt > 0 THEN COALESCE(FLOOR(UNIX_TIMESTAMP(retention_lease_expires_at)), 0) ELSE " + retentionEligibleAt(kind) + " END"
	const projection = fields + ", ready_at FROM ("
	source := "SELECT " + fields + ", " + readyAt + " AS ready_at FROM " + table + " WHERE " + retentionAvailable + " AND "
	var args []any
	parts := make([]string, 0, len(scans))
	for _, scan := range scans {
		args = append(args, defaultDays)
		args = append(args, scan.args...)
		args = append(args, after.ReadyAtUnixSeconds, after.ReadyAtUnixSeconds, after.MediaID, limit)
		if len(scans) == 1 {
			return "SELECT " + retentionScanTimeZone + " " + projection + source + scan.where + page, args
		}
		// Every branch uses the global cursor and order, so only its first
		// page can contribute to the result of the final merge.
		parts = append(parts, "(SELECT "+projection+source+scan.where+page+")")
	}
	return "SELECT " + retentionScanTimeZone + " " + projection + strings.Join(parts, " UNION ALL ") +
		") AS page ORDER BY ready_at, id LIMIT ?", append(args, limit)
}

func retentionAge(kind portsmedia.MaintenanceKind) string {
	return "CAST(UNIX_TIMESTAMP() AS SIGNED) - (" + retentionEligibleAt(kind) + ")"
}

func retentionEligibleAt(kind portsmedia.MaintenanceKind) string {
	days := "?"
	if kind == portsmedia.MaintenanceRecording {
		days = "COALESCE(retention_days, ?)"
	}
	return "CAST(UNIX_TIMESTAMP(created_at) AS SIGNED) + CAST(" + days + " AS SIGNED) * 86400"
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.UTC()
}

func affected(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

var _ portsmedia.MediaMaintenanceRepository = (*Repository)(nil)
