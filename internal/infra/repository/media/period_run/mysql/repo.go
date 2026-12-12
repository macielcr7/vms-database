package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

type Repository struct{ db *mysqldb.DB }

func New(db *mysqldb.DB) *Repository {
	if db == nil {
		return &Repository{}
	}
	return &Repository{db: db.WithRepository("media_period_run")}
}

func (r *Repository) ListDuePeriodRuns(ctx context.Context, limit uint32) (portsmedia.DuePeriodRuns, error) {
	if limit == 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, TIMESTAMPDIFF(SECOND, release_at, UTC_TIMESTAMP(6)) FROM period_recordings
WHERE release_at <= UTC_TIMESTAMP(6)
  AND (status IN ('pending','scheduled') OR (status = 'processing' AND
       (run_lease_expires_at IS NULL OR run_lease_expires_at <= UTC_TIMESTAMP(6))))
ORDER BY release_at ASC, id ASC LIMIT ?`, limit)
	if err != nil {
		return portsmedia.DuePeriodRuns{}, err
	}
	defer rows.Close()
	var due portsmedia.DuePeriodRuns
	for rows.Next() {
		var id, age uint64
		if err := rows.Scan(&id, &age); err != nil {
			return portsmedia.DuePeriodRuns{}, err
		}
		due.IDs = append(due.IDs, id)
		due.OldestDueAgeSeconds = max(due.OldestDueAgeSeconds, age)
	}
	return due, rows.Err()
}

func (r *Repository) SchedulePeriodRun(ctx context.Context, id uint64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE period_recordings
SET status = 'scheduled', status_message = 'queued_for_release'
WHERE id = ? AND status = 'pending'`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ClaimPeriodRun locks the request and creates/links its replay in the same transaction.
func (r *Repository) ClaimPeriodRun(ctx context.Context, id uint64, owner string, ttl uint32) (portsmedia.PeriodRun, error) {
	var out portsmedia.PeriodRun
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var userID, replayID, unstartedID sql.NullInt64
		var leaseUntil sql.NullTime
		if err := tx.QueryRowContext(ctx, `SELECT id, dvr_id, camera_id, user_id, start_time, end_time,
release_at, status, replay_session_id, run_lease_expires_at FROM period_recordings WHERE id = ? FOR UPDATE`, id).
			Scan(&out.ID, &out.DvrID, &out.CameraID, &userID, &out.StartTime, &out.EndTime,
				&out.ReleaseAt, &out.PeriodStatus, &replayID, &leaseUntil); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				out.PeriodStatus = "missing"
				return nil
			}
			return err
		}
		if userID.Valid {
			out.UserID = uint64(userID.Int64)
		}
		var now time.Time
		// Read the database clock after the lock so waiting cannot shorten a grant.
		if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
			return err
		}
		if out.ReleaseAt.After(now) || (out.PeriodStatus != "pending" && out.PeriodStatus != "scheduled" && out.PeriodStatus != "processing") ||
			(out.PeriodStatus == "processing" && leaseUntil.Valid && leaseUntil.Time.After(now)) {
			return nil
		}

		if replayID.Valid && replayID.Int64 > 0 {
			out.ReplaySessionID = uint64(replayID.Int64)
		} else {
			res, err := tx.ExecContext(ctx, `INSERT INTO replay_sessions
(camera_id, dvr_id, user_id, start_time, end_time, status, file_name, file_path, file_size, conversion_status, period_run_unstarted_for_id)
VALUES (?, ?, ?, ?, ?, 'pending', NULL, NULL, 0, 'pending', ?)`, out.CameraID, out.DvrID, userID, out.StartTime, out.EndTime, id)
			if err != nil {
				return err
			}
			newID, err := res.LastInsertId()
			if err != nil {
				return err
			}
			out.ReplaySessionID = uint64(newID)
		}
		var replayPath sql.NullString
		var created time.Time
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(status, 'pending'), file_path, created_at, period_run_unstarted_for_id FROM replay_sessions WHERE id = ? FOR UPDATE`, out.ReplaySessionID).
			Scan(&out.ReplayStatus, &replayPath, &created, &unstartedID); err != nil {
			return err
		}
		out.ReplayProvenUnstarted = unstartedID.Valid && unstartedID.Int64 > 0 && uint64(unstartedID.Int64) == out.ID && out.ReplayStatus == "pending"
		out.ReplayFilePath = strings.TrimSpace(replayPath.String)
		if out.ReplayFilePath == "" && out.ReplayStatus == "pending" {
			created = created.UTC()
			name := fmt.Sprintf("replay_%d.dav", out.ReplaySessionID)
			out.ReplayFilePath = fmt.Sprintf("replays/%04d/%02d/%02d/%s", created.Year(), created.Month(), created.Day(), name)
			if _, err := tx.ExecContext(ctx, `UPDATE replay_sessions SET file_name = ?, file_path = ? WHERE id = ?`, name, out.ReplayFilePath, out.ReplaySessionID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE period_recordings SET
status_message = CASE WHEN status = 'processing' AND status_message IS NOT NULL THEN status_message ELSE 'starting_replay' END,
status = 'processing', replay_session_id = ?, run_owner_token = ?,
run_lease_expires_at = TIMESTAMPADD(SECOND, ?, UTC_TIMESTAMP(6)) WHERE id = ?`,
			out.ReplaySessionID, owner, ttl, id); err != nil {
			return err
		}
		out.Acquired = true
		out.PeriodStatus = "processing"
		return nil
	})
	return out, err
}

// errLeaseExpired causes a rollback if a claim expired while waiting for a replay lock.
var errLeaseExpired = errors.New("period run lease expired")

// FinishPeriodRun checks the claim and linked replay again while holding both locks.
// Marking an Engine attempt retains the lease and clears the positive no-dispatch proof.
func (r *Repository) FinishPeriodRun(ctx context.Context, id uint64, owner string, expectedReplayID uint64, failed, markAttempt bool, message string) (bool, error) {
	var updated bool
	err := mysqldb.WithTx(ctx, r.db, func(tx *mysqldb.Tx) error {
		var replayID, unstartedID sql.NullInt64
		var currentOwner sql.NullString
		var until sql.NullTime
		var currentStatus string
		if err := tx.QueryRowContext(ctx, `SELECT status, replay_session_id, run_owner_token, run_lease_expires_at
FROM period_recordings WHERE id = ? FOR UPDATE`, id).Scan(&currentStatus, &replayID, &currentOwner, &until); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		var now time.Time
		if err := tx.QueryRowContext(ctx, `SELECT UTC_TIMESTAMP(6)`).Scan(&now); err != nil {
			return err
		}
		if currentStatus != "processing" || !currentOwner.Valid || currentOwner.String != owner || !until.Valid || !until.Time.After(now) ||
			!replayID.Valid || replayID.Int64 <= 0 || uint64(replayID.Int64) != expectedReplayID {
			return nil
		}

		var replayStatus, conversionStatus string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(status, 'pending'), conversion_status, period_run_unstarted_for_id FROM replay_sessions WHERE id = ? FOR UPDATE`, replayID.Int64).
			Scan(&replayStatus, &conversionStatus, &unstartedID); err != nil {
			return err
		}
		if value := []rune(message); len(value) > 500 {
			message = string(value[:500])
		}

		if markAttempt {
			if failed || replayStatus != "pending" {
				return nil
			}
			// Clearing proof on the replay also protects other period requests that
			// a legacy API may have linked to this same replay.
			if _, err := tx.ExecContext(ctx, `UPDATE replay_sessions SET period_run_unstarted_for_id = NULL WHERE id = ?`, replayID.Int64); err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `UPDATE period_recordings SET status_message = ?
WHERE id = ? AND status = 'processing' AND replay_session_id = ? AND run_owner_token = ? AND run_lease_expires_at > UTC_TIMESTAMP(6)`, message, id, expectedReplayID, owner)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n == 0 {
				// An unchanged reason can be a MySQL no-op. Distinguish it from an expired claim.
				var valid bool
				if err := tx.QueryRowContext(ctx, `SELECT run_lease_expires_at > UTC_TIMESTAMP(6) FROM period_recordings WHERE id = ?`, id).Scan(&valid); err != nil {
					return err
				}
				if !valid {
					return errLeaseExpired
				}
			}
			updated = true
			return nil
		}

		status := "completed"
		if failed {
			status = "failed"
			if replayStatus != "failed" {
				// Only a new, still-pending replay with durable positive proof can be
				// failed for a deterministic catalogue rejection.
				if message != "camera_not_recordable" || replayStatus != "pending" || conversionStatus != "pending" ||
					!unstartedID.Valid || unstartedID.Int64 <= 0 || uint64(unstartedID.Int64) != id {
					return nil
				}
				if _, err := tx.ExecContext(ctx, `UPDATE replay_sessions SET status = 'failed', conversion_status = 'skipped', conversion_error = ?, period_run_unstarted_for_id = NULL WHERE id = ?`, message, replayID.Int64); err != nil {
					return err
				}
			}
		} else {
			if replayStatus == "failed" {
				status, message = "failed", "replay_failed"
			}
			// A terminal Engine result must never be regressed by the Scheduler.
			if _, err := tx.ExecContext(ctx, `UPDATE replay_sessions SET status = 'downloading', period_run_unstarted_for_id = NULL WHERE id = ? AND status = 'pending'`, replayID.Int64); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE period_recordings SET status = ?, status_message = ?,
run_owner_token = NULL, run_lease_expires_at = NULL
WHERE id = ? AND status = 'processing' AND replay_session_id = ? AND run_owner_token = ? AND run_lease_expires_at > UTC_TIMESTAMP(6)`, status, message, id, expectedReplayID, owner)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errLeaseExpired
		}
		updated = true
		return nil
	})
	if errors.Is(err, errLeaseExpired) {
		return false, nil
	}
	return updated, err
}

var _ portsmedia.PeriodRunRepository = (*Repository)(nil)
