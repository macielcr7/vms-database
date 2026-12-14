package mysql

import (
	"context"
	"database/sql"
	"errors"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

var _ ports.RecoveryRepository = (*Repository)(nil)

// GetRecovery reads the target, settings, and metrics from one snapshot.
func (r *Repository) GetRecovery(ctx context.Context, target ports.RecoveryTarget) (ports.RecoveryReport, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return ports.RecoveryReport{}, err
	}
	defer tx.Rollback()
	report, err := loadRecoveryTarget(ctx, tx, target, false)
	if err != nil {
		return ports.RecoveryReport{}, err
	}
	if target.Scope != ports.RecoveryScopeGlobal {
		policy, err := loadRecoveryPolicy(ctx, tx, target)
		if err != nil {
			return ports.RecoveryReport{}, err
		}
		if policy.appliesTo(report) {
			report.Mode, report.MaxSeconds, report.Revision = policy.mode, policy.maxSeconds, policy.revision
		}
	}
	if err := completeRecoveryReport(ctx, tx, &report); err != nil {
		return ports.RecoveryReport{}, err
	}
	return report, tx.Commit()
}

// SetRecovery atomically compares the observed ancestry and revision before updating a policy.
func (r *Repository) SetRecovery(ctx context.Context, update ports.RecoveryUpdate) (ports.RecoveryReport, error) {
	if update.Scope == ports.RecoveryScopeGlobal {
		return ports.RecoveryReport{}, portscommon.ErrForbidden
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return ports.RecoveryReport{}, err
	}
	defer tx.Rollback()
	report, err := loadRecoveryTarget(ctx, tx, update.RecoveryTarget, true)
	if err != nil {
		return ports.RecoveryReport{}, err
	}
	if update.CondominiumID != report.CondominiumID || update.DvrID != report.DvrID {
		return ports.RecoveryReport{}, portscommon.ErrConflict
	}
	// Read after locking the target. An absent policy needs no gap lock because
	// other edits for this target must take the same catalog lock before reading.
	policy, err := loadRecoveryPolicy(ctx, tx, update.RecoveryTarget)
	if err != nil {
		return ports.RecoveryReport{}, err
	}
	var observedRevision uint64
	if policy.appliesTo(report) {
		observedRevision = policy.revision
	}
	if update.Revision != observedRevision {
		return ports.RecoveryReport{}, portscommon.ErrConflict
	}
	if err := saveRecoveryPolicy(ctx, tx, update, policy.revision); err != nil {
		return ports.RecoveryReport{}, err
	}
	report.Mode, report.MaxSeconds, report.Revision = update.Mode, update.MaxSeconds, policy.revision+1
	if err := completeRecoveryReport(ctx, tx, &report); err != nil {
		return ports.RecoveryReport{}, err
	}
	return report, tx.Commit()
}

func loadRecoveryTarget(ctx context.Context, tx *mysqldb.Tx, target ports.RecoveryTarget, lock bool) (ports.RecoveryReport, error) {
	report := ports.RecoveryReport{
		Scope: target.Scope, TargetID: target.TargetID, Mode: ports.RecoveryModeInherit,
		CapacityVisible: target.RequestCondominiumID == 0,
	}
	var query string
	switch target.Scope {
	case ports.RecoveryScopeGlobal:
		report.CondominiumID = target.RequestCondominiumID
		return report, nil
	case ports.RecoveryScopeCondominium:
		query = `SELECT name, id, 0 FROM condominiums
WHERE id=? AND (?=0 OR id=?)`
	case ports.RecoveryScopeDVR:
		query = `SELECT name, COALESCE(condominium_id,0), id FROM dvrs
WHERE id=? AND (?=0 OR condominium_id=?)`
	case ports.RecoveryScopeCamera:
		query = `SELECT c.name, COALESCE(d.condominium_id,0), d.id
FROM cameras c JOIN dvrs d ON d.id=c.dvr_id
WHERE c.id=? AND (?=0 OR d.condominium_id=?)`
	default:
		return ports.RecoveryReport{}, portscommon.ErrNotFound
	}
	if lock {
		// Hold the catalog rows through commit so reparenting cannot race the write.
		query += " FOR UPDATE"
	}
	err := tx.QueryRowContext(ctx, query, target.TargetID, target.RequestCondominiumID, target.RequestCondominiumID).
		Scan(&report.TargetName, &report.CondominiumID, &report.DvrID)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.RecoveryReport{}, portscommon.ErrNotFound
	}
	return report, err
}

type recoveryPolicyRow struct {
	condominiumID uint64
	dvrID         uint64
	mode          string
	maxSeconds    uint32
	revision      uint64
}

func (p recoveryPolicyRow) appliesTo(target ports.RecoveryReport) bool {
	return p.revision != 0 && p.condominiumID == target.CondominiumID && p.dvrID == target.DvrID
}

func loadRecoveryPolicy(ctx context.Context, tx *mysqldb.Tx, target ports.RecoveryTarget) (recoveryPolicyRow, error) {
	var row recoveryPolicyRow
	err := tx.QueryRowContext(ctx, `SELECT condominium_id, dvr_id, mode, max_seconds, revision
FROM recording_recovery_policies WHERE scope=? AND target_id=?`, target.Scope, target.TargetID).
		Scan(&row.condominiumID, &row.dvrID, &row.mode, &row.maxSeconds, &row.revision)
	if errors.Is(err, sql.ErrNoRows) {
		return recoveryPolicyRow{}, nil
	}
	return row, err
}

func saveRecoveryPolicy(ctx context.Context, tx *mysqldb.Tx, update ports.RecoveryUpdate, storedRevision uint64) error {
	if storedRevision == 0 {
		_, err := tx.ExecContext(ctx, `INSERT INTO recording_recovery_policies
(scope,target_id,condominium_id,dvr_id,mode,max_seconds,revision,updated_by,updated_at)
VALUES (?,?,?,?,?,?,1,?,UTC_TIMESTAMP(6))`, update.Scope, update.TargetID, update.CondominiumID,
			update.DvrID, update.Mode, update.MaxSeconds, update.UserID)
		return err
	}
	// Preserve the revision through inherit and reparenting, including when the
	// previous tenant's row was hidden and the editor observed revision zero.
	res, err := tx.ExecContext(ctx, `UPDATE recording_recovery_policies
SET condominium_id=?, dvr_id=?, mode=?, max_seconds=?, revision=revision+1, updated_by=?, updated_at=UTC_TIMESTAMP(6)
WHERE scope=? AND target_id=? AND revision=?`, update.CondominiumID, update.DvrID, update.Mode, update.MaxSeconds,
		update.UserID, update.Scope, update.TargetID, storedRevision)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return portscommon.ErrConflict
	}
	return nil
}
