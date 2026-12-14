package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	common "github.com/macielcr7/vms-database/internal/domain/repository/common"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const (
	coverageGap    = "RECORDING_COVERAGE_GAP"
	coverageReview = "RECORDING_COVERAGE_REVIEW"
	coverageSource = "vms-scheduler"
)

type occurrence struct {
	schedule, camera, dvr, condo uint64
	start, end, now              time.Time
	alertID                      sql.NullInt64
	sameScope, eligible          bool
	recoveryEligible             bool
	grace                        time.Duration
	policy                       domain.AutoRecoveryPolicy
}

// The indexed due cursor serializes one occurrence, not all the cameras in
// the batch. Neither media nor the currently editable schedule is modified.
func (r *Repository) CheckNextRecordingCoverage(ctx context.Context, grace time.Duration, policy domain.AutoRecoveryPolicy) (ports.CoverageChange, error) {
	var change ports.CoverageChange
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		run := occurrence{grace: grace, policy: policy}
		var channel, condo sql.NullInt64
		err := tx.QueryRowContext(ctx, `
SELECT s.schedule_id, s.scheduled_start, s.scheduled_end, s.coverage_camera_id,
       s.coverage_dvr_id, s.coverage_alert_id, UTC_TIMESTAMP(),
       s.coverage_channel,s.coverage_condominium_id
FROM recording_schedule_runs s FORCE INDEX (idx_schedule_coverage_due)
WHERE s.coverage_check_at <= TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP())
 AND (s.lease_expires_at IS NULL OR s.lease_expires_at <= UTC_TIMESTAMP(6))
ORDER BY s.coverage_check_at,s.schedule_id,s.scheduled_start
LIMIT 1 FOR UPDATE SKIP LOCKED`, -int(grace/time.Second)).Scan(
			&run.schedule, &run.start, &run.end, &run.camera, &run.dvr, &run.alertID, &run.now, &channel, &condo)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		// Use the same camera lock as manual reservations before the first
		// consistent read. Never upgrade a shared lock on a competing run.
		lock := " FOR SHARE"
		run.recoveryEligible = policy.Allows(run.camera) && run.now.Sub(run.end) <= 24*time.Hour
		if run.recoveryEligible {
			lock = " FOR UPDATE OF c FOR SHARE OF d"
		}
		err = tx.QueryRowContext(ctx, `SELECT COALESCE(c.status='active' AND c.recording_enabled AND d.status='active',0)
FROM cameras c JOIN dvrs d ON d.id=c.dvr_id
WHERE c.id=? AND d.id=? AND c.channel=? AND d.condominium_id <=> ?`+lock, run.camera, run.dvr, channel, condo).Scan(&run.eligible)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		run.sameScope = err == nil
		if condo.Valid {
			run.condo = uint64(condo.Int64)
		}
		change.Checked = true
		return r.checkOccurrence(ctx, tx, run, &change)
	})
	if err != nil {
		return ports.CoverageChange{}, err
	}
	return change, nil
}

// A NULL check time is terminal. The initial cursor is the immutable end of
// the occurrence. Subsequent checks also respect the scheduler's grace period.
func (run occurrence) save(ctx context.Context, tx *mysqldb.Tx, next any, reason string) error {
	var recoveryReason, checkedAt, recoveryNext any
	if reason != "" {
		recoveryReason, checkedAt = reason, run.now.UTC()
		if nextAt, ok := next.(time.Time); ok {
			recoveryNext = nextAt.UTC().Add(run.grace)
		}
	}
	_, err := tx.ExecContext(ctx, `
UPDATE recording_schedule_runs SET coverage_check_at=?,coverage_alert_id=?,
 recovery_reason=?,recovery_checked_at=?,recovery_next_at=?
WHERE schedule_id=? AND scheduled_start=?`, next, run.alertID, recoveryReason, checkedAt, recoveryNext, run.schedule, run.start)
	return err
}

func (r *Repository) checkOccurrence(ctx context.Context, tx *mysqldb.Tx, run occurrence, change *ports.CoverageChange) error {
	age := run.now.Sub(run.end)
	// Avoid inferring loss from retention after a long outage. Never apply a
	// historic occurrence to another tenant after a move or reassignment.
	if !run.sameScope || !run.end.After(run.start) || age > 7*24*time.Hour || (!run.alertID.Valid && age > 24*time.Hour) {
		reason := ""
		if run.alertID.Valid && age > 7*24*time.Hour {
			reason = domain.CoverageRecoveryExpired
		}
		return run.save(ctx, tx, nil, reason)
	}
	var existing domain.Alert
	if run.alertID.Valid {
		alert, err := scanAlert(tx.QueryRowContext(ctx, selectAlertByIDQuery+" FOR UPDATE", run.alertID.Int64))
		if err != nil && !errors.Is(err, common.ErrNotFound) {
			return err
		}
		if err != nil || alert.Resolved || alert.Source != coverageSource || (alert.AlertType != coverageGap && alert.AlertType != coverageReview) ||
			alert.ResourceType == nil || *alert.ResourceType != "camera" || alert.ResourceID == nil || *alert.ResourceID != run.camera {
			// A manual resolution or removal must not reopen the incident.
			return run.save(ctx, tx, nil, "")
		}
		existing = alert
	}
	catalog, err := run.readMedia(ctx, tx)
	if err != nil {
		return err
	}
	result, gaps := domain.RecordingCoverageDetails(run.start, run.end, catalog.items)
	if result.Gaps == 0 && !result.Uncertain {
		if run.alertID.Valid {
			resolved, changed, err := r.resolveWithHistoryTx(ctx, tx, existing.ID, ports.ResolveAlertParams{ResolvedAt: run.now})
			if err != nil {
				return err
			}
			if changed {
				change.Resolved = &resolved
			}
		}
		state := "covered"
		if change.Resolved != nil {
			state = "recovered"
		}
		if err := run.observe(ctx, tx, state, nil); err != nil {
			return err
		}
		return run.save(ctx, tx, nil, "")
	}
	if catalog.pending && age < 15*time.Minute {
		change.Deferred = true
		return run.save(ctx, tx, run.now, domain.CoverageRecoveryPendingMedia)
	}
	params := run.alertParams(result, catalog)
	if !run.alertID.Valid {
		opened, err := insertOpenAlertTx(ctx, tx, params)
		if err != nil {
			return err
		}
		run.alertID = sql.NullInt64{Int64: int64(opened.ID), Valid: true}
		change.Opened = &opened
	} else if existing.Message != params.Message || existing.AlertType != params.AlertType {
		// Partial recovery moves the suggested interval within the same alert.
		// Preserve any acknowledgement and do not repeat the opening notification.
		_, err := tx.ExecContext(ctx, `UPDATE system_alerts SET alert_type=?,title=?,message=?,updated_at=UTC_TIMESTAMP()
WHERE id=? AND resolved=0`, params.AlertType, params.Title, params.Message, existing.ID)
		if err != nil {
			return err
		}
		existing.AlertType, existing.Title, existing.Message = params.AlertType, params.Title, params.Message
		if _, err = syncEventForAlertTx(ctx, tx, existing); err != nil {
			return err
		}
	}
	state := "gap"
	recoveryReason := ""
	if params.AlertType == coverageReview || result.Uncertain {
		state, gaps = "review", nil
		recoveryReason = domain.CoverageRecoveryUncertain
	} else {
		recoveryReason = run.recoveryReason(catalog, age)
	}
	if err := run.observe(ctx, tx, state, gaps); err != nil {
		return err
	}
	if state == "gap" && run.recoveryEligible && run.policy.Limit > 0 {
		if run.eligible && !catalog.pending {
			requested, reason, err := run.reserveRecovery(ctx, tx, gaps)
			if err != nil {
				return err
			}
			change.RecoveryRequested = requested
			recoveryReason = reason
		}
		change.RecoveryDeferred = !change.RecoveryRequested
	}
	delay := 5 * time.Minute
	if change.RecoveryRequested {
		delay = 0
	}
	if age > 24*time.Hour {
		delay = time.Hour
	}
	return run.save(ctx, tx, run.now.Add(delay), recoveryReason)
}

func (run occurrence) recoveryReason(catalog coverageCatalog, age time.Duration) string {
	switch {
	case age > 24*time.Hour:
		return domain.CoverageRecoveryExpired
	case catalog.pending:
		return domain.CoverageRecoveryPendingMedia
	case run.policy.Limit == 0:
		return domain.CoverageRecoverySchedulerDisabled
	case !run.policy.Allows(run.camera), !run.eligible:
		return domain.CoverageRecoveryCameraNotAllowed
	default:
		return domain.CoverageRecoveryUncertain
	}
}

func (run occurrence) alertParams(result domain.CoverageResult, catalog coverageCatalog) domain.AlertUpsertParams {
	kind := "camera"
	a := domain.AlertUpsertParams{
		Severity: domain.AlertSeverityMedium, Source: coverageSource, ResourceType: &kind, ResourceID: &run.camera,
		AlertType: coverageReview, Title: "Revisar cobertura da gravação",
	}
	ref := fmt.Sprintf("Câmera #%d, DVR #%d, agenda #%d.", run.camera, run.dvr, run.schedule)
	if catalog.truncated || catalog.repair || result.Gaps == 0 || result.GapEnd.UTC().Truncate(time.Second).Sub(result.GapStart) < time.Second {
		reason := "A duração do MP4 diverge da referência."
		if catalog.repair {
			reason = "Há mídia em reparo ou remoção. A cobertura precisa de conferência."
		} else if catalog.truncated {
			reason = "O volume de mídias excedeu o limite de verificação."
		}
		a.Message = fmt.Sprintf("%s %s Confira o período de %s a %s.", ref, reason, run.start.UTC().Format(time.RFC3339), run.end.UTC().Format(time.RFC3339))
		return a
	}
	a.AlertType = coverageGap
	a.Title = "Lacuna na gravação agendada"
	// Only suggest complete seconds inside the uncovered window.
	start, end := (domain.CoverageGap{Start: result.GapStart, End: result.GapEnd}).WholeSeconds()
	a.Message = fmt.Sprintf("Lacuna de %s a %s. %s Sem cobertura de MP4 no catálogo por %.1f s no total. Confira a origem antes de solicitar recuperação.",
		start.Format(time.RFC3339), end.Format(time.RFC3339), ref, result.Missing.Seconds())
	return a
}
