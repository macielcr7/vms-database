package mysql

import (
	"context"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// The fixed pool is independent of the 24-hour totals. Count an old or
// orphaned reservation against capacity, but only expose work which still
// matches both the recorded origin and the caller's current scope.
func fillRecoveryMetrics(ctx context.Context, tx *mysqldb.Tx, report *ports.RecoveryReport) error {
	var camera uint64
	if report.Scope == ports.RecoveryScopeCamera {
		camera = report.TargetID
	}
	var busy uint32
	rows, err := tx.QueryContext(ctx, `SELECT p.status IN ('pending','scheduled'),d.condominium_id,d.id,c.id
 FROM recording_recovery_slots s
 LEFT JOIN period_recordings p ON p.id=s.period_id
 LEFT JOIN replay_sessions r ON r.id=p.replay_session_id
 LEFT JOIN recording_schedule_runs a ON a.schedule_id=p.auto_schedule_id AND a.scheduled_start=p.auto_scheduled_start
 LEFT JOIN cameras c ON c.id=a.coverage_camera_id AND c.channel=a.coverage_channel AND c.id=p.camera_id
 LEFT JOIN dvrs d ON d.id=a.coverage_dvr_id AND d.id=c.dvr_id AND d.id=p.dvr_id AND d.condominium_id <=> a.coverage_condominium_id
 WHERE `+mysqldb.RecoverySlotBusySQL)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var queued *bool
		var condo, dvr, cam *uint64
		if err := rows.Scan(&queued, &condo, &dvr, &cam); err != nil {
			return err
		}
		busy++
		if report.DvrID != 0 && dvr != nil && *dvr == report.DvrID && (report.CondominiumID == 0 || condo != nil && *condo == report.CondominiumID) {
			report.DVRBusy = true
		}
		if dvr == nil || cam == nil || queued == nil ||
			(report.CondominiumID != 0 && (condo == nil || *condo != report.CondominiumID)) ||
			(report.DvrID != 0 && *dvr != report.DvrID) || (camera != 0 && *cam != camera) {
			continue
		}
		if *queued {
			report.Queued++
		} else {
			report.Running++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if report.CapacityVisible && report.RuntimeKnown && busy < report.SchedulerLimit {
		report.Available = report.SchedulerLimit - busy
	}
	// Group fragments of one occurrence before averaging. A period accepted by
	// the Engine does not count as recovery until the monitor confirms coverage.
	const totals = `SELECT COALESCE(SUM(attempts),0),COALESCE(SUM(failures),0),
 COUNT(elapsed),CAST(COALESCE(ROUND(AVG(elapsed)),0) AS UNSIGNED)
 FROM (
 SELECT p.auto_schedule_id,p.auto_scheduled_start,SUM(p.auto_dispatches) attempts,
 SUM(IF(p.status='failed' OR r.status='failed' OR r.conversion_status='failed',1,0)) failures,
 CASE WHEN MAX(r.status='completed' AND r.conversion_status='completed')=1 AND MAX(h.observed_at)>=MIN(p.created_at)
 THEN TIMESTAMPDIFF(SECOND,MIN(p.created_at),MAX(h.observed_at)) END elapsed
 FROM period_recordings p
 JOIN recording_schedule_runs a ON a.schedule_id=p.auto_schedule_id AND a.scheduled_start=p.auto_scheduled_start
 JOIN cameras c ON c.id=p.camera_id AND c.id=a.coverage_camera_id AND c.channel=a.coverage_channel
 JOIN dvrs d ON d.id=c.dvr_id AND d.id=p.dvr_id AND d.id=a.coverage_dvr_id AND d.condominium_id <=> a.coverage_condominium_id
 LEFT JOIN replay_sessions r ON r.id=p.replay_session_id
 LEFT JOIN recording_coverage_history h ON h.id=(
   SELECT h0.id FROM recording_coverage_history h0
   WHERE h0.schedule_id=p.auto_schedule_id AND h0.scheduled_start=p.auto_scheduled_start AND h0.state='recovered'
   ORDER BY h0.id DESC LIMIT 1)
 WHERE p.created_at>=UTC_TIMESTAMP()-INTERVAL 24 HOUR AND p.auto_schedule_id IS NOT NULL
 AND (?=0 OR d.condominium_id=?) AND (?=0 OR d.id=?) AND (?=0 OR c.id=?)
 GROUP BY p.auto_schedule_id,p.auto_scheduled_start) recent`
	return tx.QueryRowContext(ctx, totals, report.CondominiumID, report.CondominiumID, report.DvrID, report.DvrID, camera, camera).
		Scan(&report.Attempts24h, &report.Failed24h, &report.Recovered24h, &report.AvgSeconds24h)
}
