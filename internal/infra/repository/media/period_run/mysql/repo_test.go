package mysql

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func setup(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(&mysqldb.DB{DB: db}), mock
}

func expectPeriodLock(mock sqlmock.Sqlmock, now time.Time, state string, replay any, lease any) {
	mock.ExpectQuery("SELECT id, dvr_id, camera_id, user_id").WithArgs(11).
		WillReturnRows(sqlmock.NewRows([]string{"id", "dvr_id", "camera_id", "user_id", "start_time", "end_time", "release_at", "status", "replay_session_id", "run_lease_expires_at", "assisted_recovery"}).
			AddRow(11, 5, 7, nil, now.Add(-time.Hour), now.Add(-time.Minute), now.Add(-time.Second), state, replay, lease, false))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
}

func TestClaimAtomicallyCreatesAndLinksReplay(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	expectPeriodLock(mock, now, "pending", nil, nil)
	mock.ExpectExec("INSERT INTO replay_sessions").WillReturnResult(sqlmock.NewResult(33, 1))
	mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), file_path, created_at").WithArgs(33).
		WillReturnRows(sqlmock.NewRows([]string{"status", "file_path", "created_at", "period_run_unstarted_for_id"}).AddRow("pending", nil, now, 11))
	mock.ExpectExec("UPDATE replay_sessions SET file_name").WithArgs("replay_33.dav", "replays/2026/03/20/replay_33.dav", 33).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE period_recordings SET.*status = 'processing'").WithArgs(33, "owner-1", 120, 11).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	out, err := repo.ClaimPeriodRun(context.Background(), 11, "owner-1", 120)
	if err != nil || !out.Acquired || out.ReplaySessionID != 33 || !out.ReplayProvenUnstarted || out.ReplayFilePath != "replays/2026/03/20/replay_33.dav" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestClaimRollsBackWhenLinkFails(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	expectPeriodLock(mock, now, "scheduled", nil, nil)
	mock.ExpectExec("INSERT INTO replay_sessions").WillReturnResult(sqlmock.NewResult(33, 1))
	mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), file_path, created_at").WithArgs(33).
		WillReturnRows(sqlmock.NewRows([]string{"status", "file_path", "created_at", "period_run_unstarted_for_id"}).AddRow("pending", nil, now, 11))
	mock.ExpectExec("UPDATE replay_sessions SET file_name").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE period_recordings SET.*status = 'processing'").WillReturnError(errors.New("link failed"))
	mock.ExpectRollback()
	if _, err := repo.ClaimPeriodRun(context.Background(), 11, "owner", 120); err == nil {
		t.Fatal("expected link failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestClaimReusesLegacyOrExpiredReplay(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	for name, lease := range map[string]any{"legacy": nil, "expired": now.Add(-time.Second)} {
		t.Run(name, func(t *testing.T) {
			repo, mock := setup(t)
			mock.ExpectBegin()
			expectPeriodLock(mock, now, "processing", 33, lease)
			mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), file_path, created_at").WithArgs(33).
				WillReturnRows(sqlmock.NewRows([]string{"status", "file_path", "created_at", "period_run_unstarted_for_id"}).AddRow("downloading", "replays/33.dav", now, nil))
			mock.ExpectExec("UPDATE period_recordings SET.*status = 'processing'").WithArgs(33, "owner-2", 120, 11).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			out, err := repo.ClaimPeriodRun(context.Background(), 11, "owner-2", 120)
			if err != nil || !out.Acquired || out.ReplaySessionID != 33 || out.ReplayProvenUnstarted || out.ReplayStatus != "downloading" {
				t.Fatalf("out=%+v err=%v", out, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestActiveClaimCannotBeStolen(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	expectPeriodLock(mock, now, "processing", 33, now.Add(time.Minute))
	mock.ExpectCommit()
	out, err := repo.ClaimPeriodRun(context.Background(), 11, "other-owner", 120)
	if err != nil || out.Acquired {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinishCannotRegressTerminalReplay(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status, replay_session_id").WithArgs(11).WillReturnRows(sqlmock.NewRows([]string{"status", "replay_session_id", "run_owner_token", "run_lease_expires_at"}).AddRow("processing", 33, "owner-1", now.Add(time.Minute)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
	mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), conversion_status, period_run_unstarted_for_id FROM replay_sessions").WithArgs(33).WillReturnRows(sqlmock.NewRows([]string{"status", "conversion_status", "period_run_unstarted_for_id"}).AddRow("completed", "pending", nil))
	mock.ExpectExec("UPDATE replay_sessions SET status = 'downloading', period_run_unstarted_for_id = NULL WHERE id = \\? AND status = 'pending'").WithArgs(33).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("UPDATE period_recordings SET status = \\?").WithArgs("completed", "replay_started", 11, 33, "owner-1").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, false, false, "replay_started")
	if err != nil || !updated {
		t.Fatalf("updated=%v err=%v", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestFinishFailedRechecksReplayStatus(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status, replay_session_id").WithArgs(11).WillReturnRows(sqlmock.NewRows([]string{"status", "replay_session_id", "run_owner_token", "run_lease_expires_at"}).AddRow("processing", 33, "owner-1", now.Add(time.Minute)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
	mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), conversion_status, period_run_unstarted_for_id FROM replay_sessions").WithArgs(33).WillReturnRows(sqlmock.NewRows([]string{"status", "conversion_status", "period_run_unstarted_for_id"}).AddRow("completed", "pending", nil))
	mock.ExpectCommit()
	updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, true, false, "replay_failed")
	if err != nil || updated {
		t.Fatalf("updated=%v err=%v", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExpiredOwnerCannotFinish(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status, replay_session_id").WithArgs(11).WillReturnRows(sqlmock.NewRows([]string{"status", "replay_session_id", "run_owner_token", "run_lease_expires_at"}).AddRow("processing", 33, "owner-1", now.Add(-time.Second)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
	mock.ExpectCommit()
	updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, false, false, "replay_started")
	if err != nil || updated {
		t.Fatalf("updated=%v err=%v", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestListDueIncludesLegacyStatesAndCapsBatch(t *testing.T) {
	repo, mock := setup(t)
	mock.ExpectQuery(`release_at <= UTC_TIMESTAMP\(6\).*status IN \('pending','scheduled'\).*status = 'processing'.*run_lease_expires_at IS NULL`).WithArgs(1000).
		WillReturnRows(sqlmock.NewRows([]string{"id", "age"}).AddRow(11, 40).AddRow(12, 20))
	due, err := repo.ListDuePeriodRuns(context.Background(), 2000)
	if err != nil || len(due.IDs) != 2 || due.OldestDueAgeSeconds != 40 {
		t.Fatalf("due=%v err=%v", due, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func expectFinishLock(mock sqlmock.Sqlmock, now time.Time, until time.Time, _ any) {
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status, replay_session_id").WithArgs(11).
		WillReturnRows(sqlmock.NewRows([]string{"status", "replay_session_id", "run_owner_token", "run_lease_expires_at"}).
			AddRow("processing", 33, "owner-1", until))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
}
func expectReplayLock(mock sqlmock.Sqlmock, status, conversion string, prepared any) {
	mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), conversion_status, period_run_unstarted_for_id FROM replay_sessions").WithArgs(33).
		WillReturnRows(sqlmock.NewRows([]string{"status", "conversion_status", "period_run_unstarted_for_id"}).AddRow(status, conversion, prepared))
}

func TestCatalogFailureRequiresMatchingUnstartedReplay(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name               string
		proof              any
		status, conversion string
		fail               bool
	}{
		{"created", 11, "pending", "pending", true},
		{"legacy has no proof", nil, "pending", "pending", false},
		{"legacy relinked", 34, "pending", "pending", false},
		{"engine downloading", 11, "downloading", "pending", false},
		{"engine completed", 11, "completed", "completed", false},
		{"conversion already started", 11, "pending", "converting", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := setup(t)
			expectFinishLock(mock, now, now.Add(time.Minute), tc.proof)
			expectReplayLock(mock, tc.status, tc.conversion, tc.proof)
			if tc.fail {
				mock.ExpectExec("UPDATE replay_sessions SET status = 'failed', conversion_status = 'skipped'").WithArgs("camera_not_recordable", 33).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("UPDATE period_recordings SET status = \\?.*run_lease_expires_at > UTC_TIMESTAMP\\(6\\)").WithArgs("failed", "camera_not_recordable", 11, 33, "owner-1").WillReturnResult(sqlmock.NewResult(0, 1))
			}
			mock.ExpectCommit()
			updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, true, false, "camera_not_recordable")
			if err != nil || updated != tc.fail {
				t.Fatalf("updated=%v err=%v", updated, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMarkAttemptAndExpiredAfterReplayLock(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name  string
		rows  int64
		valid bool
		ok    bool
	}{
		{"marked", 1, true, true}, {"unchanged and valid", 0, true, true}, {"expired while locked", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := setup(t)
			expectFinishLock(mock, now, now.Add(time.Minute), 33)
			expectReplayLock(mock, "pending", "pending", 11)
			mock.ExpectQuery("SELECT p.auto_schedule_id IS NULL").WithArgs(11).WillReturnRows(sqlmock.NewRows([]string{"manual", "channel", "dvr_id"}).AddRow(true, nil, 5))
			mock.ExpectExec("UPDATE replay_sessions SET period_run_unstarted_for_id = NULL").WithArgs(33).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("UPDATE period_recordings SET status_message = \\?.*run_lease_expires_at > UTC_TIMESTAMP\\(6\\)").
				WithArgs("engine_attempt_uncertain: dispatching", 11, 33, "owner-1").WillReturnResult(sqlmock.NewResult(0, tc.rows))
			if tc.rows == 0 {
				mock.ExpectQuery("SELECT run_lease_expires_at > UTC_TIMESTAMP\\(6\\)").WithArgs(11).
					WillReturnRows(sqlmock.NewRows([]string{"valid"}).AddRow(tc.valid))
			}
			if tc.ok {
				coverageStart := now.Add(-time.Hour)
				mock.ExpectQuery("SELECT s.schedule_id,s.scheduled_start").WithArgs(uint64(11)).
					WillReturnRows(sqlmock.NewRows([]string{"schedule_id", "scheduled_start"}).AddRow(uint64(20), coverageStart))
				mock.ExpectExec("UPDATE recording_schedule_runs").WithArgs("uncertain", uint64(20), coverageStart).
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, false, true, "engine_attempt_uncertain: dispatching")
			if err != nil || updated != tc.ok {
				t.Fatalf("updated=%v err=%v", updated, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCatalogFailureRollsBackWhenLeaseExpiresWhileLocked(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	expectFinishLock(mock, now, now.Add(time.Minute), 33)
	expectReplayLock(mock, "pending", "pending", 11)
	mock.ExpectExec("UPDATE replay_sessions SET status = 'failed'").WithArgs("camera_not_recordable", 33).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE period_recordings SET status = \\?.*run_lease_expires_at > UTC_TIMESTAMP\\(6\\)").WithArgs("failed", "camera_not_recordable", 11, 33, "owner-1").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, true, false, "camera_not_recordable")
	if err != nil || updated {
		t.Fatalf("updated=%v err=%v", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChangedReplayAndExpiredOwnerCannotMark(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		expected uint64
		until    time.Time
	}{
		{"changed replay", 34, now.Add(time.Minute)}, {"expired owner", 33, now.Add(-time.Second)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := setup(t)
			expectFinishLock(mock, now, tc.until, 33)
			mock.ExpectCommit()
			updated, err := repo.FinishPeriodRun(context.Background(), 11, "owner-1", tc.expected, false, true, "engine_attempt_uncertain: dispatching")
			if err != nil || updated {
				t.Fatalf("updated=%v err=%v", updated, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClaimReplayProofBelongsToThisPeriodOnly(t *testing.T) {
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		proof     any
		unstarted bool
	}{
		{"original request", 11, true}, {"replay linked from another request", 12, false}, {"legacy replay", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := setup(t)
			mock.ExpectBegin()
			expectPeriodLock(mock, now, "processing", 33, now.Add(-time.Second))
			mock.ExpectQuery("SELECT COALESCE\\(status, 'pending'\\), file_path, created_at, period_run_unstarted_for_id").WithArgs(33).
				WillReturnRows(sqlmock.NewRows([]string{"status", "file_path", "created_at", "proof"}).AddRow("pending", "replays/33.dav", now, tc.proof))
			mock.ExpectExec("UPDATE period_recordings SET.*status = 'processing'").WithArgs(33, "owner-2", 120, 11).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			out, err := repo.ClaimPeriodRun(context.Background(), 11, "owner-2", 120)
			if err != nil || !out.Acquired || out.ReplayProvenUnstarted != tc.unstarted {
				t.Fatalf("out=%+v err=%v", out, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAliasAttemptClearsReplayProofForOriginalRequest(t *testing.T) {
	repo, mock := setup(t)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	// Request 12 aliases replay 33, originally prepared for request 11.
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT status, replay_session_id").WithArgs(12).
		WillReturnRows(sqlmock.NewRows([]string{"status", "replay_session_id", "run_owner_token", "run_lease_expires_at"}).AddRow("processing", 33, "alias-owner", now.Add(time.Minute)))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(now))
	expectReplayLock(mock, "pending", "pending", 11)
	mock.ExpectQuery("SELECT p.auto_schedule_id IS NULL").WithArgs(12).WillReturnRows(sqlmock.NewRows([]string{"manual", "channel", "dvr_id"}).AddRow(true, nil, 5))
	mock.ExpectExec("UPDATE replay_sessions SET period_run_unstarted_for_id = NULL").WithArgs(33).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE period_recordings SET status_message = \\?.*run_lease_expires_at > UTC_TIMESTAMP\\(6\\)").
		WithArgs("engine_attempt_uncertain: dispatching", 12, 33, "alias-owner").WillReturnResult(sqlmock.NewResult(0, 1))
	coverageStart := now.Add(-time.Hour)
	mock.ExpectQuery("SELECT s.schedule_id,s.scheduled_start").WithArgs(uint64(12)).
		WillReturnRows(sqlmock.NewRows([]string{"schedule_id", "scheduled_start"}).AddRow(uint64(20), coverageStart))
	mock.ExpectExec("UPDATE recording_schedule_runs").WithArgs("uncertain", uint64(20), coverageStart).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	updated, err := repo.FinishPeriodRun(context.Background(), 12, "alias-owner", 33, false, true, "engine_attempt_uncertain: dispatching")
	if err != nil || !updated {
		t.Fatalf("alias mark: updated=%v err=%v", updated, err)
	}
	// Even a stale claim from request 11 cannot mark the shared replay failed.
	expectFinishLock(mock, now, now.Add(time.Minute), nil)
	expectReplayLock(mock, "pending", "pending", nil)
	mock.ExpectCommit()
	updated, err = repo.FinishPeriodRun(context.Background(), 11, "owner-1", 33, true, false, "camera_not_recordable")
	if err != nil || updated {
		t.Fatalf("original finish: updated=%v err=%v", updated, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
