package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// ReserveRecovery fences the previous capture and conversion before allocating a new raw path.
func (r *Repository) ReserveRecovery(ctx context.Context, replayID, expectedGeneration uint64) (media.ReplaySession, bool, error) {
	var item media.ReplaySession
	var reserved bool
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var currentStatus, conversionStatus string
		var generation, retentionAttempt uint64
		var periodRun sql.NullInt64
		var startLease sql.NullTime
		var createdAt time.Time
		err := tx.QueryRowContext(ctx, `
SELECT COALESCE(status, 'pending'), capture_generation, capture_start_lease_expires_at,
       retention_attempt, conversion_status, period_run_unstarted_for_id, created_at
FROM replay_sessions WHERE id = ? FOR UPDATE
`, replayID).Scan(&currentStatus, &generation, &startLease, &retentionAttempt, &conversionStatus, &periodRun, &createdAt)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrNotFound
		}
		if err != nil {
			return err
		}
		var now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
			return err
		}
		// The positive no-start proof also survives a storage suspension.
		// An explicit recovery may take over this failed replay, including
		// after the automatic window closes. The replay row is locked, so
		// either the automatic worker or this new generation can win, never both.
		var suspended bool
		if periodRun.Valid && currentStatus == "failed" && conversionStatus == "skipped" && generation == 0 {
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM period_recordings
 WHERE id=? AND replay_session_id=? AND auto_schedule_id IS NOT NULL
 AND status='failed' AND status_message='automatic_recovery_storage_unavailable')`, periodRun.Int64, replayID).Scan(&suspended); err != nil {
				return err
			}
		}
		if generation == expectedGeneration && retentionAttempt == 0 && conversionStatus != "completed" &&
			(!periodRun.Valid || suspended) && (currentStatus == "pending" || currentStatus == "failed") &&
			(!startLease.Valid || !startLease.Time.After(now)) {
			// Clearing dispatch proof and receiving the Engine response are
			// separate steps. Do not let an operator replace generation zero
			// while the original period worker is still responsible for it.
			var owned bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM period_recordings
 WHERE replay_session_id=? AND auto_schedule_id IS NOT NULL AND status='processing')`, replayID).Scan(&owned); err != nil {
				return err
			}
			if owned {
				item, err = getReplaySession(ctx, tx, replayID)
				return err
			}
			name := fmt.Sprintf("replay_%d.dav", replayID)
			path := fmt.Sprintf("replays/%s/attempt_%d/%s", createdAt.UTC().Format("2006/01/02"), generation+1, name)
			if _, err := tx.ExecContext(ctx, `
UPDATE replay_sessions
SET status = 'pending', capture_generation = capture_generation + 1, period_run_unstarted_for_id = NULL,
    capture_start_lease_expires_at = UTC_TIMESTAMP(6) + INTERVAL 30 SECOND,
    file_name = ?, file_path = ?, file_size = 0, source_frame_rate = '',
    conversion_status = 'pending', conversion_generation = conversion_generation + 1,
    mp4_file_name = NULL, mp4_file_path = NULL, mp4_file_size = 0, mp4_duration_seconds = 0,
    conversion_started_at = NULL, conversion_completed_at = NULL, conversion_error = NULL,
    conversion_lease_expires_at = NULL, conversion_reconcile_at = NULL,
    conversion_attempts = 0, original_deleted = FALSE
WHERE id = ?
`, name, path, replayID); err != nil {
				return err
			}
			reserved = true
		}
		item, err = getReplaySession(ctx, tx, replayID)
		return err
	})
	if err != nil {
		return media.ReplaySession{}, false, err
	}
	return item, reserved, nil
}

// UpdateCapture applies only the first terminal result of the requested capture generation.
func (r *Repository) UpdateCapture(ctx context.Context, replayID uint64, p portsmedia.ReplayCaptureUpdate) (portsmedia.ReplayCaptureResult, error) {
	var out portsmedia.ReplayCaptureResult
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var current string
		var generation, retentionAttempt uint64
		err := tx.QueryRowContext(ctx, `
SELECT COALESCE(status, 'pending'), capture_generation, retention_attempt
FROM replay_sessions WHERE id = ? FOR UPDATE
`, replayID).Scan(&current, &generation, &retentionAttempt)
		if errors.Is(err, sql.ErrNoRows) {
			return portscommon.ErrNotFound
		}
		if err != nil {
			return err
		}
		if generation != p.Generation || retentionAttempt != 0 {
			return nil
		}
		if current == p.Status {
			out.Accepted = true
			return nil
		}
		if current != "pending" && (current != "downloading" || p.Status == "downloading") {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE replay_sessions
SET status = ?, capture_start_lease_expires_at = NULL,
    source_frame_rate = CASE WHEN ? = 'completed' AND ? <> '' THEN ? ELSE source_frame_rate END,
    conversion_error = CASE WHEN ? = 'failed' AND ? <> '' THEN ? ELSE conversion_error END
WHERE id = ?
`, p.Status, p.Status, p.SourceFrameRate, p.SourceFrameRate, p.Status, p.Error, p.Error, replayID); err != nil {
			return err
		}
		out = portsmedia.ReplayCaptureResult{Accepted: true, Changed: true}
		return nil
	})
	if err != nil {
		return portsmedia.ReplayCaptureResult{}, err
	}
	return out, nil
}
