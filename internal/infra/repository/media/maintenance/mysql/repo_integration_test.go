//go:build integration

package mysql_test

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	maintenance "github.com/macielcr7/vms-database/internal/infra/repository/media/maintenance/mysql"
	recordingmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/recording/mysql"
	replaymysql "github.com/macielcr7/vms-database/internal/infra/repository/media/replay_session/mysql"
)

func TestMediaMaintenanceMySQL(t *testing.T) {
	dsn := os.Getenv("VMS_MEDIA_MAINTENANCE_TEST_DSN")
	if dsn == "" {
		t.Skip("requires VMS_MEDIA_MAINTENANCE_TEST_DSN for an empty disposable scheduler_maintenance_test schema")
	}
	cfg, err := mysqldriver.ParseDSN(dsn)
	if err != nil || cfg.DBName != "scheduler_maintenance_test" {
		t.Fatal("the test requires an empty disposable scheduler_maintenance_test schema")
	}
	cfg.ParseTime = true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	for _, table := range []string{"recordings", "replay_sessions"} {
		createFixture(t, ctx, db, table)
	}
	execSQL(t, ctx, db, `CREATE TABLE system_alerts (
		id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
		resource_type VARCHAR(50), resource_id BIGINT UNSIGNED,
		alert_type VARCHAR(50) NOT NULL, title VARCHAR(200) NOT NULL,
		source VARCHAR(100) NOT NULL, resolved BOOLEAN DEFAULT FALSE,
		INDEX idx_system_alerts_resource (resource_type, resource_id)
	)`)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		execSQL(t, cleanupCtx, db, "DROP TABLE system_alerts")
	})
	for _, name := range []string{
		"000072_media_maintenance.up.sql", "000073_retention_candidates.up.sql",
		"000074_media_source_frame_rate.up.sql", "000075_completed_conversion_cleanup.up.sql",
	} {
		migration, err := os.ReadFile("../../../../../../migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for statement := range strings.SplitSeq(string(migration), ";") {
			if strings.TrimSpace(statement) != "" {
				execSQL(t, ctx, db, statement)
			}
		}
	}
	wrappedDB := &mysqldb.DB{DB: db}
	repo := maintenance.New(wrappedDB)

	for _, fixture := range []struct {
		kind   portsmedia.MaintenanceKind
		table  string
		update func(uint64, string, string, uint64, *time.Time) error
	}{
		{portsmedia.MaintenanceRecording, "recordings", func(id uint64, next, current string, generation uint64, started *time.Time) error {
			_, err := recordingmysql.New(wrappedDB).Update(ctx, id, portsmedia.RecordingUpdatePatch{
				ConversionStatus: &next, ExpectedConversionStatus: &current,
				ExpectedConversionGeneration: &generation, ExpectedConversionStartedAt: started,
			})
			return err
		}},
		{portsmedia.MaintenanceReplay, "replay_sessions", func(id uint64, next, current string, generation uint64, started *time.Time) error {
			_, err := replaymysql.New(wrappedDB).Update(ctx, id, portsmedia.ReplaySessionUpdatePatch{
				ConversionStatus: &next, ExpectedConversionStatus: &current,
				ExpectedConversionGeneration: &generation, ExpectedConversionStartedAt: started,
			})
			return err
		}},
	} {
		t.Run(string(fixture.kind), func(t *testing.T) {
			options := portsmedia.ConversionReconcileOptions{}
			// ID 1 was converting before the migration with a skewed start
			// timestamp. The migration gave it a fresh database-clock lease.
			page, err := repo.ListConversionReconcileCandidates(ctx, fixture.kind, options, 0, 10)
			if err != nil || len(page.Items) != 0 {
				t.Fatalf("active migrated claim: page=%+v err=%v", page, err)
			}
			if err := fixture.update(1, "converting", "converting", 5, nil); !errors.Is(err, portscommon.ErrConflict) {
				t.Fatalf("direct takeover of a live worker: %v", err)
			}

			// For claims written after rollout, the DB lease and generation
			// control publication, independently of the scheduler's clock.
			execSQL(t, ctx, db, "UPDATE "+fixture.table+" SET conversion_lease_expires_at = TIMESTAMPADD(SECOND, -1, CURRENT_TIMESTAMP), updated_at = updated_at WHERE id = 1")
			page, err = repo.ListConversionReconcileCandidates(ctx, fixture.kind, options, 0, 1)
			if err != nil || len(page.Items) != 1 || page.OldestBacklogAgeSeconds == 0 {
				t.Fatalf("expired converting claim: page=%+v err=%v", page, err)
			}
			observed := page.Items[0].Observation
			if err := fixture.update(1, "completed", "converting", 5, &observed.StartedAt); !errors.Is(err, portscommon.ErrConflict) {
				t.Fatalf("expired worker was allowed to complete: %v", err)
			}
			unmatched := observed
			unmatched.LeaseExpiresAt = observed.LeaseExpiresAt.Add(-time.Second)
			if _, applied, err := repo.PrepareConversionReconcile(ctx, fixture.kind, unmatched, true); err != nil || applied {
				t.Fatalf("unmatched owner: applied=%v err=%v", applied, err)
			}
			generation, applied, err := repo.PrepareConversionReconcile(ctx, fixture.kind, observed, true)
			if err != nil || !applied || generation != 6 {
				t.Fatalf("recover: generation=%d applied=%v err=%v", generation, applied, err)
			}
			if _, applied, err := repo.PrepareConversionReconcile(ctx, fixture.kind, observed, true); err != nil || applied {
				t.Fatalf("duplicate recovery: applied=%v err=%v", applied, err)
			}
			page, err = repo.ListConversionReconcileCandidates(ctx, fixture.kind, options, 0, 10)
			if err != nil || len(page.Items) != 0 || page.OldestBacklogAgeSeconds == 0 {
				t.Fatalf("queued backoff still contributes to age: page=%+v err=%v", page, err)
			}

			// Legacy rows written by an older Database replica have no lease
			// and may lack started_at, but the update's DB clock is available.
			execSQL(t, ctx, db, "INSERT INTO "+fixture.table+" (id, status, conversion_status, updated_at) VALUES (2, 'completed', 'converting', TIMESTAMPADD(MINUTE, -20, CURRENT_TIMESTAMP))")
			page, err = repo.ListConversionReconcileCandidates(ctx, fixture.kind, options, 1, 1)
			if err != nil || len(page.Items) != 1 || !page.Items[0].Observation.StartedAt.IsZero() || !page.Items[0].Observation.LeaseExpiresAt.IsZero() {
				t.Fatalf("legacy claim: page=%+v err=%v", page, err)
			}
			if generation, applied, err := repo.PrepareConversionReconcile(ctx, fixture.kind, page.Items[0].Observation, true); err != nil || !applied || generation != 1 {
				t.Fatalf("legacy recovery: generation=%d applied=%v err=%v", generation, applied, err)
			}

			execSQL(t, ctx, db, "INSERT INTO "+fixture.table+" (id, status, conversion_status, conversion_generation, file_path, mp4_file_path, created_at) VALUES"+
				"(3, 'failed', 'pending', 0, 'aborted.dav', NULL, TIMESTAMPADD(DAY, -31, CURRENT_TIMESTAMP)),"+
				"(4, 'completed', 'failed', 3, 'retry.dav', NULL, TIMESTAMPADD(DAY, -31, CURRENT_TIMESTAMP)),"+
				"(5, 'completed', 'failed', 3, 'reserved.dav', 'reserved.mp4', TIMESTAMPADD(DAY, -31, CURRENT_TIMESTAMP)),"+
				"(6, 'failed', 'pending', 0, 'recent.dav', NULL, CURRENT_TIMESTAMP)")
			expired, err := repo.ListRetentionCandidates(ctx, fixture.kind, 30, portsmedia.RetentionCursor{}, 10)
			if err != nil || len(expired.Items) != 3 || expired.Items[0].MediaID != 3 || expired.OldestBacklogAgeSeconds < 86400 {
				t.Fatalf("retention eligible rows: page=%+v err=%v", expired, err)
			}
			if err := fixture.update(4, "queued", "failed", 3, nil); err != nil {
				t.Fatalf("queue explicit retry: %v", err)
			}
			if reservation, err := repo.ReserveRetention(ctx, fixture.kind, 30, expired.Items[1]); err != nil || reservation.Attempt != 0 {
				t.Fatalf("stale retention candidate: reservation=%+v err=%v", reservation, err)
			}
			reserved := reserveConcurrently(t, ctx, repo, fixture.kind, expired.Items[2])
			if reserved.Attempt != 1 || reserved.OriginalFilePath != "reserved.dav" || reserved.Mp4FilePath != "reserved.mp4" {
				t.Fatalf("wrong reservation snapshot: %+v", reserved)
			}
			if err := fixture.update(5, "queued", "failed", 3, nil); !errors.Is(err, portscommon.ErrConflict) {
				t.Fatalf("explicit retry displaced retention: %v", err)
			}
			execSQL(t, ctx, db, "UPDATE "+fixture.table+" SET retention_lease_expires_at = TIMESTAMPADD(SECOND, -10, CURRENT_TIMESTAMP) WHERE id = 5")
			if deleted, err := repo.FinishRetention(ctx, fixture.kind, 5, reserved.Attempt); err != nil || deleted {
				t.Fatalf("expired retention owner could finish: deleted=%v err=%v", deleted, err)
			}
			execSQL(t, ctx, db, "INSERT INTO "+fixture.table+" (id, status, conversion_status, created_at) VALUES "+
				"(7, 'failed', 'pending', TIMESTAMPADD(DAY, -45, CURRENT_TIMESTAMP)), "+
				"(8, 'failed', 'pending', TIMESTAMPADD(DAY, -30, CURRENT_TIMESTAMP))")
			// A failed removal must yield to work already overdue, then
			// return before media that became eligible after the retry.
			var cursor portsmedia.RetentionCursor
			for _, want := range []uint64{7, 3, 5, 8} {
				page, err := repo.ListRetentionCandidates(ctx, fixture.kind, 30, cursor, 1)
				if err != nil || len(page.Items) != 1 || page.Items[0].MediaID != want {
					t.Fatalf("retention order after %+v: want id %d, page=%+v err=%v", cursor, want, page, err)
				}
				cursor = portsmedia.RetentionCursor{
					MediaID:            page.Items[0].MediaID,
					ReadyAtUnixSeconds: page.Items[0].ReadyAtUnixSeconds,
				}
			}
			resumed, err := repo.ListRetentionCandidates(ctx, fixture.kind, 90, portsmedia.RetentionCursor{}, 10)
			if err != nil || len(resumed.Items) != 1 || resumed.Items[0].Attempt != 1 {
				t.Fatalf("reserved deletion must resume even after policy changes: page=%+v err=%v", resumed, err)
			}
			second, err := repo.ReserveRetention(ctx, fixture.kind, 90, resumed.Items[0])
			if err != nil || second.Attempt != 2 {
				t.Fatalf("resume reservation: reservation=%+v err=%v", second, err)
			}
			if deleted, err := repo.FinishRetention(ctx, fixture.kind, 5, reserved.Attempt); err != nil || deleted {
				t.Fatalf("old attempt could finalize a resumed reservation: deleted=%v err=%v", deleted, err)
			}
			if deleted, err := repo.FinishRetention(ctx, fixture.kind, 5, second.Attempt); err != nil || !deleted {
				t.Fatalf("finish resumed removal: deleted=%v err=%v", deleted, err)
			}

			t.Run("completed cleanup", func(t *testing.T) {
				testCompletedCleanup(t, ctx, db, repo, fixture.kind, fixture.table)
			})
		})
	}

	t.Run("retention while Convert checks a published MP4", func(t *testing.T) {
		db.SetMaxOpenConns(1)
		execSQL(t, ctx, db, "SET SESSION time_zone = '+00:00'")
		execSQL(t, ctx, db, "SET SESSION timestamp = 1796990400")
		t.Run("recording", func(t *testing.T) {
			testRetentionReview(t, ctx, db, repo, portsmedia.MaintenanceRecording, "recordings", recordingmysql.New(wrappedDB).Delete)
		})
		t.Run("replay", func(t *testing.T) {
			testRetentionReview(t, ctx, db, repo, portsmedia.MaintenanceReplay, "replay_sessions", replaymysql.New(wrappedDB).Delete)
		})
	})

	t.Run("recording retention cutoffs", func(t *testing.T) {
		// Use one session and a frozen clock to test expiry on the exact second.
		db.SetMaxOpenConns(1)
		execSQL(t, ctx, db, "SET SESSION time_zone = '+05:30'")
		execSQL(t, ctx, db, "SET SESSION timestamp = 1796990400")
		execSQL(t, ctx, db, "DELETE FROM recordings")
		execSQL(t, ctx, db, `
INSERT INTO recordings (id, status, conversion_status, retention_days, created_at, retention_attempt, retention_lease_expires_at)
VALUES
  (1, 'failed', 'pending', 7, CURRENT_TIMESTAMP - INTERVAL 7 DAY - INTERVAL 1 SECOND, 0, NULL),
  (2, 'failed', 'pending', 7, CURRENT_TIMESTAMP - INTERVAL 7 DAY, 0, NULL),
  (3, 'failed', 'pending', 7, CURRENT_TIMESTAMP - INTERVAL 7 DAY + INTERVAL 1 SECOND, 0, NULL),
  (4, 'failed', 'pending', NULL, CURRENT_TIMESTAMP - INTERVAL 30 DAY, 0, NULL),
  (5, 'failed', 'pending', 90, CURRENT_TIMESTAMP - INTERVAL 60 DAY, 0, NULL),
  (6, 'failed', 'pending', 4294967295, CURRENT_TIMESTAMP - INTERVAL 60 DAY, 0, NULL),
  (7, 'processing', 'queued', 90, NULL, 1, NULL),
  (8, 'processing', 'queued', 90, CURRENT_TIMESTAMP, 1, CURRENT_TIMESTAMP - INTERVAL 2 SECOND),
  (9, 'processing', 'queued', 90, CURRENT_TIMESTAMP, 1, CURRENT_TIMESTAMP + INTERVAL 2 SECOND)`)

		assertPages := func(days uint32, want []uint64) {
			t.Helper()
			var cursor portsmedia.RetentionCursor
			var got []uint64
			for range len(want) {
				page, err := repo.ListRetentionCandidates(ctx, portsmedia.MaintenanceRecording, days, cursor, 2)
				if err != nil {
					t.Fatal(err)
				}
				if cursor.MediaID == 0 && page.OldestBacklogAgeSeconds != 1 {
					t.Fatalf("backlog age for %d days = %d, want 1 second", days, page.OldestBacklogAgeSeconds)
				}
				if len(page.Items) == 0 {
					break
				}
				for _, item := range page.Items {
					got = append(got, item.MediaID)
					cursor = portsmedia.RetentionCursor{MediaID: item.MediaID, ReadyAtUnixSeconds: item.ReadyAtUnixSeconds}
				}
			}
			if !slices.Equal(got, want) {
				t.Fatalf("candidates for %d days = %v, want %v", days, got, want)
			}
		}
		assertPages(30, []uint64{7, 8, 1, 2, 4})
		assertPages(math.MaxUint32, []uint64{7, 8, 1, 2})

		execSQL(t, ctx, db, "UPDATE recordings SET retention_days = 0, created_at = CURRENT_TIMESTAMP + INTERVAL (id-2) SECOND WHERE id IN (2, 3)")
		assertPages(30, []uint64{7, 8, 1, 2, 4})

		var zone string
		if err := db.QueryRowContext(ctx, "SELECT @@session.time_zone").Scan(&zone); err != nil || zone != "+05:30" {
			t.Fatalf("session time zone after retention scans = %q, err=%v", zone, err)
		}
	})

	t.Run("recording zero retention and policy changes", func(t *testing.T) {
		db.SetMaxOpenConns(1)
		execSQL(t, ctx, db, "SET SESSION time_zone = '+05:30'")
		execSQL(t, ctx, db, "SET SESSION timestamp = 1796990400")
		execSQL(t, ctx, db, "DELETE FROM recordings")
		execSQL(t, ctx, db, `
INSERT INTO recordings (id, status, conversion_status, retention_days, created_at, retention_attempt, retention_lease_expires_at)
VALUES
  (1,  'failed',     'pending',    0,    CURRENT_TIMESTAMP - INTERVAL 2 HOUR, 0, NULL),
  (2,  'completed',  'completed',  0,    CURRENT_TIMESTAMP, 0, NULL),
  (3,  'completed',  'completed',  0,    CURRENT_TIMESTAMP + INTERVAL 1 SECOND, 0, NULL),
  (4,  'completed',  'completed',  NULL, CURRENT_TIMESTAMP - INTERVAL 30 DAY - INTERVAL 1 HOUR, 0, NULL),
  (5,  'completed',  'completed',  NULL, CURRENT_TIMESTAMP - INTERVAL 30 DAY + INTERVAL 1 SECOND, 0, NULL),
  (6,  'completed',  'failed',     7,    CURRENT_TIMESTAMP - INTERVAL 7 DAY - INTERVAL 10 MINUTE, 0, NULL),
  (7,  'completed',  'skipped',    7,    CURRENT_TIMESTAMP - INTERVAL 7 DAY + INTERVAL 1 SECOND, 0, NULL),
  (8,  'failed',     'pending',    90,   CURRENT_TIMESTAMP - INTERVAL 30 DAY, 0, NULL),
  (9,  'completed',  'pending',    0,    CURRENT_TIMESTAMP - INTERVAL 10 DAY, 0, NULL),
  (10, 'completed',  'queued',     0,    CURRENT_TIMESTAMP - INTERVAL 10 DAY, 0, NULL),
  (11, 'completed',  'converting', 0,    CURRENT_TIMESTAMP - INTERVAL 10 DAY, 0, NULL),
  (12, 'processing', 'failed',     0,    CURRENT_TIMESTAMP - INTERVAL 10 DAY, 0, NULL),
  (13, 'failed',     'queued',     0,    CURRENT_TIMESTAMP - INTERVAL 10 DAY, 0, NULL),
  (14, 'failed',     'completed',  0,    CURRENT_TIMESTAMP - INTERVAL 30 MINUTE, 0, NULL),
  (16, 'processing', 'queued',     90,   CURRENT_TIMESTAMP - INTERVAL 3 DAY, 1, NULL),
  (17, 'processing', 'queued',     90,   CURRENT_TIMESTAMP - INTERVAL 4 DAY, 1, CURRENT_TIMESTAMP - INTERVAL 30 SECOND),
  (18, 'processing', 'queued',     0,    CURRENT_TIMESTAMP - INTERVAL 60 DAY, 1, CURRENT_TIMESTAMP + INTERVAL 30 SECOND),
  (20, 'completed',  'skipped',    0,    CURRENT_TIMESTAMP - INTERVAL 2 HOUR, 0, NULL),
  (21, 'completed',  'completed',  NULL, CURRENT_TIMESTAMP, 0, NULL),
  (22, 'completed',  'completed',  NULL, CURRENT_TIMESTAMP + INTERVAL 1 SECOND, 0, NULL)`)

		// The active lease on ID 18 is not pageable, but still contributes to
		// backlog age. IDs 1 and 20 share a ready time and cross a page boundary.
		items := assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceRecording, 30, 2, 60*86400,
			[]uint64{16, 1, 20, 4, 14, 6, 17, 2})
		zeroItems := assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceRecording, 0, 2, 60*86400,
			[]uint64{16, 4, 5, 1, 20, 14, 6, 17, 2, 21})
		assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceRecording, math.MaxUint32, 2, 60*86400,
			[]uint64{16, 1, 20, 14, 6, 17, 2})
		for _, days := range []uint32{0, 30, math.MaxUint32} {
			assertRetentionMatchesReference(t, ctx, db, repo, days)
		}

		// Recheck the current policy when claiming a candidate. Once a claim
		// exists, however, a later policy change cannot strand the retry.
		if reservation, err := repo.ReserveRetention(ctx, portsmedia.MaintenanceRecording, 30, zeroItems[21]); err != nil || reservation.Attempt != 0 {
			t.Fatalf("changed default must reject inherited zero candidate: reservation=%+v err=%v", reservation, err)
		}
		candidate := items[2]
		execSQL(t, ctx, db, "UPDATE recordings SET retention_days = 90 WHERE id = 2")
		if reservation, err := repo.ReserveRetention(ctx, portsmedia.MaintenanceRecording, 30, candidate); err != nil || reservation.Attempt != 0 {
			t.Fatalf("changed policy must reject stale candidate: reservation=%+v err=%v", reservation, err)
		}
		execSQL(t, ctx, db, "UPDATE recordings SET retention_days = 0 WHERE id = 2")
		if reservation, err := repo.ReserveRetention(ctx, portsmedia.MaintenanceRecording, 30, candidate); err != nil || reservation.Attempt != 1 {
			t.Fatalf("zero policy should allow claim: reservation=%+v err=%v", reservation, err)
		}
		execSQL(t, ctx, db, "UPDATE recordings SET retention_days = 90, retention_lease_expires_at = CURRENT_TIMESTAMP - INTERVAL 1 SECOND WHERE id = 2")
		page, err := repo.ListRetentionCandidates(ctx, portsmedia.MaintenanceRecording, 90, portsmedia.RetentionCursor{}, 100)
		if err != nil {
			t.Fatal(err)
		}
		var retry portsmedia.RetentionCandidate
		for _, item := range page.Items {
			if item.MediaID == 2 {
				retry = item
			}
		}
		if retry.Attempt != 1 {
			t.Fatalf("reserved deletion disappeared after policy change: %+v", page.Items)
		}
		if reservation, err := repo.ReserveRetention(ctx, portsmedia.MaintenanceRecording, 90, retry); err != nil || reservation.Attempt != 2 {
			t.Fatalf("resume after policy change: reservation=%+v err=%v", reservation, err)
		}
		execSQL(t, ctx, db, "UPDATE recordings SET retention_days = 0 WHERE id = 7")
		page, err = repo.ListRetentionCandidates(ctx, portsmedia.MaintenanceRecording, 30, portsmedia.RetentionCursor{}, 100)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(page.Items, func(item portsmedia.RetentionCandidate) bool { return item.MediaID == 7 }) {
			t.Fatalf("new zero policy did not make recording eligible: %+v", page.Items)
		}
	})

	t.Run("replay global zero retention", func(t *testing.T) {
		db.SetMaxOpenConns(1)
		execSQL(t, ctx, db, "SET SESSION time_zone = '+00:00'")
		execSQL(t, ctx, db, "SET SESSION timestamp = 1796990400")
		execSQL(t, ctx, db, "DELETE FROM replay_sessions")
		execSQL(t, ctx, db, `
INSERT INTO replay_sessions (id, status, conversion_status, retention_days, created_at, retention_attempt, retention_lease_expires_at)
VALUES
  (1, 'completed', 'completed', 90, CURRENT_TIMESTAMP - INTERVAL 1 DAY, 0, NULL),
  (2, 'failed', 'pending', NULL, CURRENT_TIMESTAMP, 0, NULL),
  (3, 'completed', 'skipped', 0, CURRENT_TIMESTAMP + INTERVAL 1 SECOND, 0, NULL),
  (4, 'completed', 'queued', 0, CURRENT_TIMESTAMP - INTERVAL 2 DAY, 0, NULL),
  (5, 'processing', 'queued', NULL, CURRENT_TIMESTAMP - INTERVAL 3 DAY, 1, CURRENT_TIMESTAMP + INTERVAL 1 MINUTE),
  (6, 'processing', 'queued', NULL, CURRENT_TIMESTAMP - INTERVAL 3 DAY, 1, CURRENT_TIMESTAMP - INTERVAL 1 MINUTE)`)
		// The recording-only override column has no effect on replay retention.
		assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceReplay, 0, 1, 3*86400, []uint64{1, 6, 2})
		assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceReplay, 30, 1, 0, []uint64{6})
	})

	t.Run("legacy zero dates", func(t *testing.T) {
		db.SetMaxOpenConns(1)
		execSQL(t, ctx, db, "SET SESSION time_zone = '+00:00'")
		execSQL(t, ctx, db, "SET SESSION timestamp = 1796990400")
		var previousSQLMode string
		if err := db.QueryRowContext(ctx, "SELECT @@session.sql_mode").Scan(&previousSQLMode); err != nil {
			t.Fatal(err)
		}
		execSQL(t, ctx, db, "SET SESSION sql_mode = ''")
		defer func() {
			if _, err := db.ExecContext(ctx, "SET SESSION sql_mode = ?", previousSQLMode); err != nil {
				t.Errorf("restore sql_mode: %v", err)
			}
		}()
		execSQL(t, ctx, db, "DELETE FROM recordings")
		execSQL(t, ctx, db, `
INSERT INTO recordings (id, status, conversion_status, retention_days, created_at, retention_attempt)
VALUES
  (1, 'failed', 'pending', 0, '0000-00-00 00:00:00', 0),
  (2, 'failed', 'pending', NULL, '0000-00-00 00:00:00', 0),
  (3, 'failed', 'pending', 7, '0000-00-00 00:00:00', 0),
  (4, 'processing', 'queued', 0, '0000-00-00 00:00:00', 1),
  (5, 'failed', 'pending', 0, CURRENT_TIMESTAMP, 0)`)
		for _, days := range []uint32{0, 30, math.MaxUint32} {
			assertRetentionMatchesReference(t, ctx, db, repo, days)
		}
	})

	t.Run("daylight saving transition", func(t *testing.T) {
		db.SetMaxOpenConns(1)
		// On Nov 1 the zero-day cutoff crosses the repeated hour. A day
		// later the one-day cutoff crosses it for positive/inherited policies.
		for _, timestamp := range []string{"1793513400", "1793599800"} {
			execSQL(t, ctx, db, "SET SESSION time_zone = '+00:00'")
			execSQL(t, ctx, db, "SET SESSION timestamp = "+timestamp)
			execSQL(t, ctx, db, "DELETE FROM recordings")
			execSQL(t, ctx, db, `
INSERT INTO recordings (id, status, conversion_status, retention_days, created_at)
VALUES
  (1, 'failed', 'pending', 0, CURRENT_TIMESTAMP - INTERVAL 20 MINUTE),
  (2, 'failed', 'pending', 0, CURRENT_TIMESTAMP + INTERVAL 1 SECOND),
  (3, 'failed', 'pending', 1, CURRENT_TIMESTAMP - INTERVAL 1 DAY - INTERVAL 20 MINUTE),
  (4, 'failed', 'pending', NULL, CURRENT_TIMESTAMP - INTERVAL 1 DAY - INTERVAL 20 MINUTE),
  (5, 'failed', 'pending', 1, CURRENT_TIMESTAMP - INTERVAL 1 DAY + INTERVAL 1 SECOND)`)
			if _, err := db.ExecContext(ctx, "SET SESSION time_zone = 'America/New_York'"); err != nil {
				var mysqlErr *mysqldriver.MySQLError
				if errors.As(err, &mysqlErr) && mysqlErr.Number == 1298 {
					t.Skip("MySQL time zone tables do not contain America/New_York")
				}
				t.Fatal(err)
			}
			assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceRecording, 1, 1, 20*60, []uint64{1, 3, 4})
			var zone string
			if err := db.QueryRowContext(ctx, "SELECT @@session.time_zone").Scan(&zone); err != nil || zone != "America/New_York" {
				t.Fatalf("session time zone after scan = %q, err=%v", zone, err)
			}
		}
	})

	t.Run("zero override does not scan the whole recent catalog", func(t *testing.T) {
		db.SetMaxOpenConns(1)
		execSQL(t, ctx, db, "SET SESSION time_zone = '+00:00'")
		execSQL(t, ctx, db, "SET SESSION timestamp = 1796990400")
		execSQL(t, ctx, db, "DELETE FROM recordings")
		execSQL(t, ctx, db, `
INSERT INTO recordings (id, status, conversion_status, retention_days, created_at)
VALUES (1, 'failed', 'pending', 0, CURRENT_TIMESTAMP - INTERVAL 1 DAY)`)
		// All 100,000 recent rows have a 30-day effective policy. A single
		// unrelated zero override must not pull them into the coarse scan.
		execSQL(t, ctx, db, `
INSERT INTO recordings (id, status, conversion_status, retention_days, created_at)
WITH digits AS (
  SELECT 0 n UNION ALL SELECT 1 UNION ALL SELECT 2 UNION ALL SELECT 3 UNION ALL SELECT 4
  UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7 UNION ALL SELECT 8 UNION ALL SELECT 9
)
SELECT 1000 + a.n + 10*b.n + 100*c.n + 1000*d.n + 10000*e.n,
       'completed', 'completed', IF(MOD(a.n, 2) = 0, NULL, 30), CURRENT_TIMESTAMP - INTERVAL 1 DAY
FROM digits a CROSS JOIN digits b CROSS JOIN digits c CROSS JOIN digits d CROSS JOIN digits e`)
		execSQL(t, ctx, db, "ANALYZE TABLE recordings")
		before := handlerReads(t, ctx, db)
		page, err := repo.ListRetentionCandidates(ctx, portsmedia.MaintenanceRecording, 30, portsmedia.RetentionCursor{}, 10)
		if err != nil || len(page.Items) != 1 || page.Items[0].MediaID != 1 || page.OldestBacklogAgeSeconds != 86400 {
			t.Fatalf("zero override among recent rows: page=%+v err=%v", page, err)
		}
		reads := handlerReads(t, ctx, db) - before
		// Session handler counters cover table/index traversal rather than a
		// version-specific textual EXPLAIN plan. Allow a wide margin for the
		// optimizer while rejecting scans of most of the 100,000-row fixture.
		if reads >= 10000 {
			t.Fatalf("zero override caused %d handler reads for a 100,000-row recent catalog", reads)
		}
		t.Logf("handler reads for the age and first candidate page: %d", reads)
	})
}

func createFixture(t *testing.T, ctx context.Context, db *sql.DB, table string) {
	t.Helper()
	execSQL(t, ctx, db, "CREATE TABLE "+table+" ("+
		"id BIGINT UNSIGNED PRIMARY KEY, status VARCHAR(16) NOT NULL, conversion_status VARCHAR(16) NOT NULL,"+
		"conversion_generation BIGINT UNSIGNED NOT NULL DEFAULT 0, conversion_started_at TIMESTAMP NULL,"+
		"file_path VARCHAR(500), mp4_file_path VARCHAR(500), original_deleted BOOLEAN DEFAULT FALSE, retention_days INT UNSIGNED,"+
		"created_at TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP,"+
		"updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP)")
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanupCtx, "DROP TABLE "+table); err != nil {
			t.Errorf("drop fixture %s: %v", table, err)
		}
	})
	if table == "recordings" {
		execSQL(t, ctx, db, "CREATE INDEX idx_recordings_retention_days ON recordings (retention_days)")
	}
	execSQL(t, ctx, db, "INSERT INTO "+table+" (id, status, conversion_status, conversion_generation, conversion_started_at, created_at)"+
		" VALUES (1, 'completed', 'converting', 5, TIMESTAMPADD(HOUR, -24, CURRENT_TIMESTAMP), TIMESTAMPADD(HOUR, -25, CURRENT_TIMESTAMP))")
}

func testCompletedCleanup(t *testing.T, ctx context.Context, db *sql.DB, repo *maintenance.Repository, kind portsmedia.MaintenanceKind, table string) {
	t.Helper()
	execSQL(t, ctx, db, "INSERT INTO "+table+` (
		id, status, conversion_status, conversion_generation, file_path, mp4_file_path,
		original_deleted, retention_attempt, source_frame_rate
	) VALUES
		(101, 'completed', 'completed', 9, 'raw.dav', 'raw.g9.mp4', 0, 0, '12/1'),
		(102, 'completed', 'completed', 2, 'other.dav', 'other.g2.mp4', NULL, 0, ''),
		(103, 'completed', 'completed', 1, 'deleted.dav', 'deleted.g1.mp4', 1, 0, ''),
		(104, 'completed', 'completed', 1, ' ', 'no-path.g1.mp4', 0, 0, ''),
		(105, 'completed', 'completed', 1, 'reserved.dav', 'reserved.g1.mp4', 0, 1, ''),
		(106, 'completed', 'completed', 1, 'missing.dav', 'missing.g1.mp4', 0, 0, ''),
		(107, 'failed', 'completed', 1, 'failed.dav', 'failed.g1.mp4', 0, 0, ''),
		(108, 'completed', 'completed', 1, 'fixed.dav', 'fixed.g1.mp4', 0, 0, '')`)
	defer execSQL(t, ctx, db, "DELETE FROM "+table+" WHERE id BETWEEN 101 AND 108")
	alert := func(id uint64, alertType, source string, resolved bool) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `INSERT INTO system_alerts
			(resource_type, resource_id, alert_type, title, source, resolved)
			VALUES (?, ?, ?, 'Converted media requires repair', ?, ?)`, string(kind), id, alertType, source, resolved); err != nil {
			t.Fatal(err)
		}
	}
	alert(102, "MEDIA_MISSING", "vms-scheduler", false)
	alert(106, "MEDIA_MISSING", "vms-convert", false)
	alert(108, "STORAGE_WARNING", "vms-convert", true)

	page, err := repo.ListConversionReconcileCandidates(ctx, kind, portsmedia.ConversionReconcileOptions{}, 100, 10)
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("older clients should not receive completed media: page=%+v err=%v", page, err)
	}
	options := portsmedia.ConversionReconcileOptions{IncludeCompletedCleanup: true}
	page, err = repo.ListConversionReconcileCandidates(ctx, kind, options, 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	var cleanup []portsmedia.ConversionReconcileCandidate
	var ids []uint64
	for _, item := range page.Items {
		if item.Observation.Status == "completed" {
			cleanup = append(cleanup, item)
			ids = append(ids, item.Observation.MediaID)
		}
	}
	if !slices.Equal(ids, []uint64{101, 102, 108}) {
		t.Fatalf("cleanup candidates=%v, want [101 102 108]", ids)
	}
	if cleanup[0].SourceFrameRate != "12/1" || cleanup[0].TargetFilePath != "raw.g9.mp4" {
		t.Fatalf("cleanup lost persisted media metadata: %+v", cleanup[0])
	}

	wrongGeneration := cleanup[0].Observation
	wrongGeneration.Generation--
	if _, applied, err := repo.PrepareConversionReconcile(ctx, kind, wrongGeneration, true); err != nil || applied {
		t.Fatalf("stale cleanup observation: applied=%v err=%v", applied, err)
	}

	type reservation struct {
		generation uint64
		applied    bool
		err        error
	}
	results := make(chan reservation, 2)
	for range cap(results) {
		go func() {
			generation, applied, err := repo.PrepareConversionReconcile(ctx, kind, cleanup[0].Observation, true)
			results <- reservation{generation: generation, applied: applied, err: err}
		}()
	}
	successes := 0
	for range cap(results) {
		result := <-results
		if result.err != nil || result.generation != 9 {
			t.Fatalf("cleanup reservation: %+v", result)
		}
		if result.applied {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("%d schedulers reserved the same cleanup", successes)
	}

	alert(102, "STORAGE_WARNING", "vms-convert", false)
	if _, applied, err := repo.PrepareConversionReconcile(ctx, kind, cleanup[1].Observation, true); err != nil || applied {
		t.Fatalf("repair alert created after listing: applied=%v err=%v", applied, err)
	}
	execSQL(t, ctx, db, "UPDATE "+table+" SET original_deleted = 1 WHERE id = 108")
	if _, applied, err := repo.PrepareConversionReconcile(ctx, kind, cleanup[2].Observation, true); err != nil || applied {
		t.Fatalf("cleanup finished after listing: applied=%v err=%v", applied, err)
	}
	page, err = repo.ListConversionReconcileCandidates(ctx, kind, options, 100, 10)
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("backoff not respected: page=%+v err=%v", page, err)
	}

	// A lost reservation or publish response leaves the same completed row due
	// again when its retry timestamp expires.
	execSQL(t, ctx, db, "UPDATE "+table+" SET conversion_reconcile_at = CURRENT_TIMESTAMP(6) - INTERVAL 1 SECOND WHERE id = 101")
	page, err = repo.ListConversionReconcileCandidates(ctx, kind, options, 100, 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].Observation != cleanup[0].Observation {
		t.Fatalf("completed row did not retain its retry state: page=%+v err=%v", page, err)
	}
	if generation, applied, err := repo.PrepareConversionReconcile(ctx, kind, page.Items[0].Observation, true); err != nil || !applied || generation != 9 {
		t.Fatalf("retry cleanup: generation=%d applied=%v err=%v", generation, applied, err)
	}
}

func testRetentionReview(t *testing.T, ctx context.Context, db *sql.DB, repo *maintenance.Repository,
	kind portsmedia.MaintenanceKind, table string, legacyDelete func(context.Context, uint64) (bool, error),
) {
	t.Helper()
	execSQL(t, ctx, db, "DELETE FROM "+table)
	execSQL(t, ctx, db, "DELETE FROM system_alerts")
	execSQL(t, ctx, db, "INSERT INTO "+table+` (
		id, status, conversion_status, conversion_generation, file_path, mp4_file_path,
		original_deleted, created_at
	) VALUES
		(1, 'completed', 'completed', 3, 'raw.dav', '.conversion/3/raw.mp4', 0, CURRENT_TIMESTAMP - INTERVAL 60 DAY),
		(2, 'completed', 'completed', 0, 'old.dav', 'old.mp4', NULL, CURRENT_TIMESTAMP - INTERVAL 31 DAY)`)
	repair := func(id uint64, class string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `INSERT INTO system_alerts
			(resource_type, resource_id, alert_type, title, source)
			VALUES (?, ?, ?, 'Converted media requires repair', 'vms-convert')`, string(kind), id, class); err != nil {
			t.Fatal(err)
		}
	}
	reserve := func(observed portsmedia.RetentionCandidate, want uint64) {
		t.Helper()
		got, err := repo.ReserveRetention(ctx, kind, 0, observed)
		if err != nil || got.Attempt != want {
			t.Fatalf("reserve %+v: got %+v, err=%v, want attempt %d", observed, got, err, want)
		}
	}

	// The MP4 is committed but Convert has not yet had a chance to alert.
	generation := portsmedia.RetentionCandidate{MediaID: 1, ConversionStatus: "completed", ConversionGeneration: 3}
	legacy := assertRetentionPages(t, ctx, repo, kind, 0, 1, 31*86400, []uint64{2})[2]
	reserve(generation, 0)
	execSQL(t, ctx, db, "UPDATE "+table+" SET original_deleted = NULL WHERE id = 1")
	assertRetentionPages(t, ctx, repo, kind, 30, 1, 86400, []uint64{2})
	if deleted, err := legacyDelete(ctx, 1); err != nil || deleted {
		t.Fatalf("legacy delete bypassed pending verification: deleted=%v err=%v", deleted, err)
	}

	// An alert arriving after listing must also stop a stale claim, including
	// a legacy MP4 with no generation. Neither case should inflate backlog.
	repair(1, "STORAGE_WARNING")
	repair(2, "MEDIA_MISSING")
	reserve(legacy, 0)
	if deleted, err := legacyDelete(ctx, 2); err != nil || deleted {
		t.Fatalf("legacy delete bypassed repair: deleted=%v err=%v", deleted, err)
	}
	assertRetentionPages(t, ctx, repo, kind, 0, 1, 0, nil)
	assertRetentionPages(t, ctx, repo, kind, 30, 1, 0, nil)
	execSQL(t, ctx, db, "UPDATE system_alerts SET resolved = 1 WHERE resource_id = 1")
	reserve(generation, 0) // Closing an alert alone does not confirm DAV cleanup.
	execSQL(t, ctx, db, "UPDATE "+table+" SET original_deleted = 1 WHERE id = 1")
	execSQL(t, ctx, db, `INSERT INTO system_alerts (resource_type, resource_id, alert_type, title, source)
		SELECT IF(resource_type = 'recording', 'replay', 'recording'), resource_id, alert_type, title, source
		FROM system_alerts WHERE resource_id = 1`)
	assertRetentionPages(t, ctx, repo, kind, 30, 1, 30*86400, []uint64{1})
	reserve(generation, 1)

	// A previously reserved removal cannot resume while a repair is open.
	repair(1, "STORAGE_WARNING")
	if deleted, err := repo.FinishRetention(ctx, kind, 1, 1); err != nil || deleted {
		t.Fatalf("owner finalized during repair: deleted=%v err=%v", deleted, err)
	}
	execSQL(t, ctx, db, "UPDATE "+table+" SET retention_lease_expires_at = CURRENT_TIMESTAMP - INTERVAL 1 SECOND WHERE id = 1")
	generation.Attempt = 1
	reserve(generation, 0)
	assertRetentionPages(t, ctx, repo, kind, 30, 1, 0, nil)
	execSQL(t, ctx, db, "UPDATE system_alerts SET resolved = 1 WHERE resource_id = 1")
	reserve(generation, 2)
	if deleted, err := repo.FinishRetention(ctx, kind, 1, 2); err != nil || !deleted {
		t.Fatalf("repair resolved: deleted=%v err=%v", deleted, err)
	}
}

func assertRetentionPages(t *testing.T, ctx context.Context, repo *maintenance.Repository, kind portsmedia.MaintenanceKind, days, limit uint32, age uint64, want []uint64) map[uint64]portsmedia.RetentionCandidate {
	t.Helper()
	var cursor portsmedia.RetentionCursor
	var got []uint64
	items := make(map[uint64]portsmedia.RetentionCandidate)
	for pageNumber := 0; ; pageNumber++ {
		page, err := repo.ListRetentionCandidates(ctx, kind, days, cursor, limit)
		if err != nil {
			t.Fatal(err)
		}
		wantAge := uint64(0)
		if pageNumber == 0 {
			wantAge = age
		}
		if page.OldestBacklogAgeSeconds != wantAge {
			t.Fatalf("%s with %d days, page %d: backlog age=%d, want %d", kind, days, pageNumber, page.OldestBacklogAgeSeconds, wantAge)
		}
		if len(page.Items) == 0 {
			break
		}
		for _, item := range page.Items {
			if _, duplicate := items[item.MediaID]; duplicate {
				t.Fatalf("%s with %d days returned duplicate ID %d", kind, days, item.MediaID)
			}
			if item.ReadyAtUnixSeconds < cursor.ReadyAtUnixSeconds || (item.ReadyAtUnixSeconds == cursor.ReadyAtUnixSeconds && item.MediaID <= cursor.MediaID) {
				t.Fatalf("%s with %d days did not advance cursor %+v: %+v", kind, days, cursor, item)
			}
			items[item.MediaID] = item
			got = append(got, item.MediaID)
			cursor = portsmedia.RetentionCursor{MediaID: item.MediaID, ReadyAtUnixSeconds: item.ReadyAtUnixSeconds}
		}
		if len(got) > len(want) {
			t.Fatalf("%s with %d days returned too many IDs: %v, want %v", kind, days, got, want)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s with %d days: candidates=%v, want %v", kind, days, got, want)
	}
	return items
}

// This deliberately omits the scan's coarse cutoff and evaluates the original
// exact eligibility expression, including the MySQL behavior of zero dates.
func assertRetentionMatchesReference(t *testing.T, ctx context.Context, db *sql.DB, repo *maintenance.Repository, days uint32) {
	t.Helper()
	const eligible = `(retention_attempt > 0 OR
  (status IN ('completed', 'failed') AND
   (conversion_status IN ('completed', 'failed', 'skipped') OR (status = 'failed' AND conversion_status = 'pending')) AND
   CAST(UNIX_TIMESTAMP() AS SIGNED) -
     (CAST(UNIX_TIMESTAMP(created_at) AS SIGNED) + CAST(COALESCE(retention_days, ?) AS SIGNED) * 86400) >= 0))`
	const ageQuery = `SELECT COALESCE(GREATEST(MAX(CAST(UNIX_TIMESTAMP() AS SIGNED) -
  (CAST(UNIX_TIMESTAMP(created_at) AS SIGNED) + CAST(COALESCE(retention_days, ?) AS SIGNED) * 86400)), 0), 0)
FROM recordings WHERE ` + eligible
	var age uint64
	if err := db.QueryRowContext(ctx, ageQuery, days, days).Scan(&age); err != nil {
		t.Fatal(err)
	}
	const pageQuery = `SELECT id, conversion_status, conversion_generation, retention_attempt,
  CASE WHEN retention_attempt > 0 THEN COALESCE(FLOOR(UNIX_TIMESTAMP(retention_lease_expires_at)), 0)
  ELSE CAST(UNIX_TIMESTAMP(created_at) AS SIGNED) + CAST(COALESCE(retention_days, ?) AS SIGNED) * 86400 END AS ready_at
FROM recordings WHERE (retention_lease_expires_at IS NULL OR retention_lease_expires_at <= CURRENT_TIMESTAMP(6)) AND ` + eligible + `
ORDER BY ready_at, id`
	rows, err := db.QueryContext(ctx, pageQuery, days, days)
	if err != nil {
		t.Fatal(err)
	}
	var want []uint64
	reference := make(map[uint64]portsmedia.RetentionCandidate)
	for rows.Next() {
		var item portsmedia.RetentionCandidate
		if err := rows.Scan(&item.MediaID, &item.ConversionStatus, &item.ConversionGeneration, &item.Attempt, &item.ReadyAtUnixSeconds); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		want = append(want, item.MediaID)
		reference[item.MediaID] = item
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	got := assertRetentionPages(t, ctx, repo, portsmedia.MaintenanceRecording, days, 1, age, want)
	for id, expected := range reference {
		if got[id] != expected {
			t.Fatalf("candidate %d with %d days = %+v, reference %+v", id, days, got[id], expected)
		}
	}
}

func handlerReads(t *testing.T, ctx context.Context, db *sql.DB) uint64 {
	t.Helper()
	rows, err := db.QueryContext(ctx, `SHOW SESSION STATUS WHERE Variable_name IN
  ('Handler_read_first', 'Handler_read_key', 'Handler_read_next', 'Handler_read_prev', 'Handler_read_rnd', 'Handler_read_rnd_next')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var total uint64
	for rows.Next() {
		var name string
		var value uint64
		if err := rows.Scan(&name, &value); err != nil {
			t.Fatal(err)
		}
		total += value
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return total
}

func execSQL(t *testing.T, ctx context.Context, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query); err != nil {
		t.Fatal(err)
	}
}

func reserveConcurrently(t *testing.T, ctx context.Context, repo *maintenance.Repository, kind portsmedia.MaintenanceKind, candidate portsmedia.RetentionCandidate) portsmedia.RetentionReservation {
	t.Helper()
	var (
		workers  sync.WaitGroup
		attempts [2]portsmedia.RetentionReservation
		errs     [2]error
	)
	start := make(chan struct{})
	for i := range attempts {
		workers.Go(func() {
			<-start
			attempts[i], errs[i] = repo.ReserveRetention(ctx, kind, 30, candidate)
		})
	}
	close(start)
	workers.Wait()
	var winner portsmedia.RetentionReservation
	for i, attempt := range attempts {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if attempt.Attempt == 0 {
			continue
		}
		if winner.Attempt > 0 {
			t.Fatalf("two callers won the same retention lock: %+v", attempts)
		}
		winner = attempt
	}
	return winner
}
