package mysql

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	periodmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
)

// The occurrence, camera and alert are locked. Reserve only a confirmed
// whole-second gap. The existing period worker owns engine dispatch.
func (run occurrence) reserveRecovery(ctx context.Context, tx *mysqldb.Tx, gaps []domain.CoverageGap) (bool, string, error) {
	mode, source, seconds, err := mysqldb.ResolveRecoveryPolicy(ctx, tx, run.condo, run.dvr, run.camera)
	if err != nil {
		return false, "", err
	}
	if mode != "enabled" {
		return false, domain.CoverageRecoveryPolicyDisabled, nil
	}
	if source != "scheduler" {
		run.policy.MaxSeconds = min(run.policy.MaxSeconds, seconds)
	}
	// Never create a period, consume a slot or reserve a replay on a DVR
	// with no usable storage. The coverage monitor will revisit the gap.
	if blocked, err := mysqldb.RecoveryStorageBlocked(ctx, tx, run.dvr); err != nil || blocked {
		if err != nil {
			return false, "", err
		}
		return false, domain.CoverageRecoveryStorageUnavailable, nil
	}
	// A pending conversion cannot finish with automatic conversion disabled.
	var conversionEnabled bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM system_config WHERE `key`='media.auto_conversion_enabled' AND LOWER(TRIM(value)) IN ('true','1'))").Scan(&conversionEnabled); err != nil || !conversionEnabled {
		if err != nil {
			return false, "", err
		}
		return false, domain.CoverageRecoveryConversionDisabled, nil
	}
	// Bound extra catalog probes even on fragmented recordings.
	probes := 0
	reason := domain.CoverageRecoveryDurationLimit
	for _, gap := range gaps {
		start, end := gap.WholeSeconds()
		if !end.After(start) || end.Sub(start) > time.Duration(run.policy.MaxSeconds)*time.Second {
			reason = domain.CoverageRecoveryDurationLimit
			continue
		}
		if probes == 8 {
			reason = domain.CoverageRecoveryUncertain
			break
		}
		probes++
		blocked, err := periodmysql.RecoveryBlocked(ctx, tx, run.camera, start, end, true)
		if err != nil {
			return false, "", err
		}
		var retry storageRetry
		if blocked {
			reason = domain.CoverageRecoveryOverlap
			retry, err = run.lockStorageRetry(ctx, tx, start, end)
			if err != nil {
				return false, "", err
			}
			if retry.period == 0 {
				reason, err = run.recoveryOverlapReason(ctx, tx, start, end)
				if err != nil {
					return false, "", err
				}
				continue
			}
			blocked, err = periodmysql.RecoveryBlockedExcept(ctx, tx, run.camera, start, end, true, retry.period, retry.replay)
			if err != nil {
				return false, "", err
			}
			if blocked {
				reason, err = run.recoveryOverlapReason(ctx, tx, start, end)
				if err != nil {
					return false, "", err
				}
				continue
			}
		}
		slot, slotReason, err := run.freeRecoverySlot(ctx, tx)
		if err != nil {
			return false, "", err
		}
		if slot == 0 {
			return false, slotReason, nil
		}
		if retry.period != 0 {
			if err := retry.resume(ctx, tx, slot); err != nil {
				return false, "", err
			}
			return true, domain.CoverageRecoveryRequested, nil
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO period_recordings
 (dvr_id,camera_id,start_time,end_time,release_at,status,status_message,assisted_recovery,
  auto_schedule_id,auto_scheduled_start)
 VALUES (?,?,?,?,TIMESTAMPADD(SECOND,59,?),'pending','automatic_coverage_recovery',1,?,?)`,
			run.dvr, run.camera, start, end, end, run.schedule, run.start)
		if err != nil {
			return false, "", err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return false, "", err
		}
		_, err = tx.ExecContext(ctx, "UPDATE recording_recovery_slots SET period_id=? WHERE slot_id=?", id, slot)
		if err != nil {
			return false, "", err
		}
		return true, domain.CoverageRecoveryRequested, nil
	}
	return false, reason, nil
}

func (run occurrence) recoveryOverlapReason(ctx context.Context, tx *mysqldb.Tx, start, end time.Time) (string, error) {
	var message sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT p.status_message
FROM period_recordings p
WHERE p.auto_schedule_id=? AND p.auto_scheduled_start=? AND p.dvr_id=? AND p.camera_id=?
  AND p.start_time<? AND p.end_time>?
ORDER BY p.id DESC LIMIT 1`, run.schedule, run.start, run.dvr, run.camera, end, start).Scan(&message)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CoverageRecoveryOverlap, nil
	}
	if err != nil {
		return "", err
	}
	if !message.Valid {
		return domain.CoverageRecoveryOverlap, nil
	}
	switch {
	case message.String == "automatic_recovery_storage_unavailable":
		return domain.CoverageRecoveryStorageUnavailable, nil
	case strings.HasPrefix(message.String, "engine_attempt_uncertain:"), message.String == "replay_failed":
		return domain.CoverageRecoveryUncertain, nil
	case message.String == "replay_capacity_reached":
		return domain.CoverageRecoveryGlobalCapacity, nil
	case message.String == "automatic_recovery_origin_changed", message.String == "camera_not_recordable":
		return domain.CoverageRecoveryCameraNotAllowed, nil
	case message.String == "automatic_coverage_recovery", message.String == "starting_replay", message.String == "replay_started":
		return domain.CoverageRecoveryRequested, nil
	default:
		return domain.CoverageRecoveryOverlap, nil
	}
}

// Lock the fixed pool in primary-key order, independently of the number of
// historical periods. Do not release on RPC acceptance: the DVR may still be
// downloading. A pending replay with an uncertain outcome retains its slot.
func (run occurrence) freeRecoverySlot(ctx context.Context, tx *mysqldb.Tx) (uint32, string, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT s.slot_id, COALESCE(p.dvr_id,0),
  `+mysqldb.RecoverySlotBusySQL+`
FROM recording_recovery_slots s FORCE INDEX (PRIMARY)
LEFT JOIN period_recordings p ON p.id=s.period_id
LEFT JOIN replay_sessions r ON r.id=p.replay_session_id
ORDER BY s.slot_id FOR UPDATE OF s`)
	if err != nil {
		return 0, "", err
	}
	defer rows.Close()
	var free, active uint32
	for rows.Next() {
		var slot uint32
		var dvr uint64
		var busy bool
		if err := rows.Scan(&slot, &dvr, &busy); err != nil {
			return 0, "", err
		}
		if !busy {
			if free == 0 {
				free = slot
			}
			continue
		}
		active++
		// A reservation newer than this transaction's snapshot is also busy.
		if dvr == 0 || dvr == run.dvr {
			return 0, domain.CoverageRecoveryDVRBusy, nil
		}
		if active >= run.policy.Limit {
			return 0, domain.CoverageRecoveryGlobalCapacity, nil
		}
	}
	if err := rows.Err(); err != nil {
		return 0, "", err
	}
	if free == 0 {
		return 0, domain.CoverageRecoveryGlobalCapacity, nil
	}
	return free, "", nil
}
