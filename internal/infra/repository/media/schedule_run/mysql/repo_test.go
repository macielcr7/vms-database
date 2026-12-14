package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

var testOccurrence = time.Date(2026, 3, 16, 10, 0, 0, 0, time.UTC)
var testOccurrenceEnd = testOccurrence.Add(time.Hour)
var testRevisionTime = testOccurrence.Add(-time.Hour)

func TestClaimAdoptsLegacyRecordingWithoutWaitingForLegacyTTL(t *testing.T) {
	repo, mock := mockScheduleRun(t)
	ref := portsmedia.ScheduleRunRef{ScheduleID: 42, ScheduledStart: testOccurrence, AttemptToken: "new-attempt"}
	now := testOccurrence.Add(30 * time.Second)

	mock.ExpectBegin()
	expectSchedule(mock, ref, "11:00:00")
	expectMissingRun(mock, ref)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT status, response_json FROM idempotency_keys WHERE scope = 'scheduler.start_record' AND idempotency_key = ?")).
		WithArgs("schedule:42:2026-03-16T10:00:00Z").
		WillReturnRows(sqlmock.NewRows([]string{"status", "response_json"}).AddRow("started", nil))
	mock.ExpectQuery("SELECT id, file_path, status, dvr_id, camera_id, end_time FROM recordings .* LIMIT 2 FOR UPDATE").
		WithArgs(ref.ScheduleID, ref.ScheduledStart, testOccurrenceEnd, testOccurrenceEnd).
		WillReturnRows(sqlmock.NewRows(captureColumns()).AddRow(81, "recordings/81.dav", "pending", 1, 2, testOccurrenceEnd))
	expectDatabaseTime(mock, now)
	mock.ExpectExec("INSERT INTO recording_schedule_runs").
		WithArgs(ref.ScheduleID, ref.ScheduledStart, testVersion("11:00:00"), ref.AttemptToken, now.Add(attemptLease),
			uint64(81), nil, "legacy_recording", nil, testOccurrenceEnd, 2, 1, 1, 2, 1, testOccurrenceEnd).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	out, err := repo.Claim(context.Background(), ref)
	if err != nil || out.Status != portsmedia.ScheduleRunAcquired || !out.LeaseExpiresAt.Equal(now.Add(attemptLease)) || out.Outcome != "" {
		t.Fatalf("claim=%+v err=%v", out, err)
	}
}

func TestClaimTakesOverExpiredRunUsingDatabaseClock(t *testing.T) {
	repo, mock := mockScheduleRun(t)
	ref := portsmedia.ScheduleRunRef{ScheduleID: 42, ScheduledStart: testOccurrence, AttemptToken: "new-attempt"}
	now := testOccurrence.Add(46 * time.Second)

	mock.ExpectBegin()
	expectSchedule(mock, ref, "11:00:00")
	expectRun(mock, ref, "previous-attempt", testOccurrence.Add(attemptLease), 0)
	expectDatabaseTime(mock, now)
	mock.ExpectExec("UPDATE recording_schedule_runs SET schedule_version =").
		WithArgs(testVersion("11:00:00"), ref.AttemptToken, now.Add(attemptLease), ref.ScheduleID, ref.ScheduledStart).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	out, err := repo.Claim(context.Background(), ref)
	if err != nil || out.Status != portsmedia.ScheduleRunAcquired || !out.DatabaseTime.Equal(now) {
		t.Fatalf("claim=%+v err=%v", out, err)
	}
}

func TestPrepareCommitsRecordingAndAssignmentTogether(t *testing.T) {
	repo, mock := mockScheduleRun(t)
	ref := portsmedia.ScheduleRunRef{ScheduleID: 42, ScheduledStart: testOccurrence, AttemptToken: "owner"}
	now := testOccurrence.Add(30 * time.Second)

	mock.ExpectBegin()
	expectSchedule(mock, ref, "11:00:00")
	expectRun(mock, ref, "owner", testOccurrence.Add(attemptLease), 0)
	expectDatabaseTime(mock, now)
	mock.ExpectQuery("SELECT id FROM cameras .*FOR UPDATE").WithArgs(2).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(2))
	mock.ExpectQuery("SELECT EXISTS.*FROM period_recordings").WillReturnRows(sqlmock.NewRows([]string{"blocked"}).AddRow(false))
	mock.ExpectExec("INSERT INTO recordings").
		WithArgs(uint64(1), uint64(2), nil, "", "", 3570, now, testOccurrenceEnd, "scheduled", int64(42), int64(30)).
		WillReturnResult(sqlmock.NewResult(81, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT created_at FROM recordings WHERE id = ?")).
		WithArgs(uint64(81)).WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
	mock.ExpectExec("UPDATE recordings SET file_name = \\?, file_path = \\?").
		WithArgs("recording_81.dav", "recordings/2026/03/16/recording_81.dav", uint64(81)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE recordings SET root_recording_id = \\?").
		WithArgs(uint64(81), uint64(81)).WillReturnResult(sqlmock.NewResult(0, 1))
	expectDatabaseTime(mock, now.Add(time.Second))
	mock.ExpectExec("UPDATE recording_schedule_runs SET recording_id = \\?, lease_expires_at = \\?.*AND lease_expires_at > UTC_TIMESTAMP\\(6\\)").
		WithArgs(uint64(81), now.Add(time.Second).Add(attemptLease), ref.ScheduleID, ref.ScheduledStart, ref.AttemptToken).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	out, err := repo.Prepare(context.Background(), ref, 30)
	if err != nil || out.RecordingID != 81 || out.FilePath != "recordings/2026/03/16/recording_81.dav" || out.DurationSeconds != 3569 {
		t.Fatalf("prepared=%+v err=%v", out, err)
	}
}

func TestFinishRollsBackCursorWhenLeaseExpiringDuringCommit(t *testing.T) {
	repo, mock := mockScheduleRun(t)
	ref := portsmedia.ScheduleRunRef{ScheduleID: 42, ScheduledStart: testOccurrence, AttemptToken: "owner"}
	next := testOccurrence.AddDate(0, 0, 1)

	mock.ExpectBegin()
	expectSchedule(mock, ref, "11:00:00")
	expectRun(mock, ref, "owner", testOccurrence.Add(attemptLease), 81)
	mock.ExpectExec("UPDATE recording_schedules SET last_run_time = \\?, next_run_time = \\? WHERE id = \\? AND next_run_time = \\?").
		WithArgs(ref.ScheduledStart, next, ref.ScheduleID, ref.ScheduledStart).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE recordings SET status = 'processing' WHERE id = \\? AND status = 'pending'").
		WithArgs(uint64(81)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE recording_schedule_runs SET outcome = .*AND lease_expires_at > UTC_TIMESTAMP\\(6\\)").
		WithArgs(portsmedia.ScheduleRunStarted, nil, ref.ScheduleID, ref.ScheduledStart, ref.AttemptToken).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	err := repo.Finish(context.Background(), portsmedia.FinishScheduleRun{Ref: ref, Outcome: portsmedia.ScheduleRunStarted, NextRun: next})
	if !errors.Is(err, portsmedia.ErrScheduleRunOwnership) {
		t.Fatalf("expected lost ownership, got %v", err)
	}
}

func TestFinishRejectsEditedScheduleAtSameCursorAndTimestamp(t *testing.T) {
	repo, mock := mockScheduleRun(t)
	ref := portsmedia.ScheduleRunRef{ScheduleID: 42, ScheduledStart: testOccurrence, AttemptToken: "owner"}

	mock.ExpectBegin()
	expectSchedule(mock, ref, "12:00:00")
	expectRun(mock, ref, "owner", testOccurrence.Add(attemptLease), 81)
	mock.ExpectRollback()
	err := repo.Finish(context.Background(), portsmedia.FinishScheduleRun{Ref: ref, Outcome: portsmedia.ScheduleRunStarted, NextRun: testOccurrence.AddDate(0, 0, 1)})
	if !errors.Is(err, portsmedia.ErrScheduleRunOwnership) {
		t.Fatalf("expected stale attempt, got %v", err)
	}
}

func mockScheduleRun(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return New(&mysqldb.DB{DB: db}), mock
}

func expectSchedule(mock sqlmock.Sqlmock, ref portsmedia.ScheduleRunRef, end string) {
	mock.ExpectQuery("SELECT dvr_id, camera_id, .* FROM recording_schedules WHERE id = \\? FOR UPDATE").
		WithArgs(ref.ScheduleID).
		WillReturnRows(sqlmock.NewRows([]string{"dvr_id", "camera_id", "user_id", "enabled", "start_time", "end_time", "days_of_week", "status", "next_run_time", "updated_at"}).
			AddRow(1, 2, 0, true, "10:00:00", end, "[]", "active", ref.ScheduledStart, testRevisionTime))
}

func testVersion(end string) string {
	input := fmt.Sprintf("1|2|0|true|%q|%q|[]|%q|%s", "10:00:00", end, "active", testRevisionTime.Format(time.RFC3339Nano))
	return fmt.Sprintf("%x", sha256.Sum256([]byte(input)))
}

func expectRun(mock sqlmock.Sqlmock, ref portsmedia.ScheduleRunRef, owner string, expires time.Time, recordingID uint64) {
	mock.ExpectQuery("SELECT schedule_version, .* FROM recording_schedule_runs WHERE schedule_id = \\? AND scheduled_start = \\? FOR UPDATE").
		WithArgs(ref.ScheduleID, ref.ScheduledStart).
		WillReturnRows(sqlmock.NewRows([]string{"schedule_version", "owner_token", "lease_expires_at", "recording_id", "outcome", "outcome_reason"}).
			AddRow(testVersion("11:00:00"), owner, expires, recordingID, "", ""))
}

func expectMissingRun(mock sqlmock.Sqlmock, ref portsmedia.ScheduleRunRef) {
	mock.ExpectQuery("SELECT schedule_version, .* FROM recording_schedule_runs WHERE schedule_id = \\? AND scheduled_start = \\? FOR UPDATE").
		WithArgs(ref.ScheduleID, ref.ScheduledStart).
		WillReturnError(sql.ErrNoRows)
}

func expectDatabaseTime(mock sqlmock.Sqlmock, now time.Time) {
	mock.ExpectQuery(regexp.QuoteMeta("SELECT UTC_TIMESTAMP(6)")).
		WillReturnRows(sqlmock.NewRows([]string{"utc_timestamp"}).AddRow(now))
}

func captureColumns() []string {
	return []string{"id", "file_path", "status", "dvr_id", "camera_id", "end_time"}
}
