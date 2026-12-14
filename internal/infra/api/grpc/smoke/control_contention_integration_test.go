//go:build integration

package smoke_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	domainid "github.com/macielcr7/vms-database/internal/domain/entity/idempotency"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	lockoutmysql "github.com/macielcr7/vms-database/internal/infra/repository/iam/login_lockout/mysql"
	idempotencymysql "github.com/macielcr7/vms-database/internal/infra/repository/idempotency/key/mysql"
	leasemysql "github.com/macielcr7/vms-database/internal/infra/repository/lease/dvr_engine_lease/mysql"
	livemysql "github.com/macielcr7/vms-database/internal/infra/repository/media/live_stream_session/mysql"
)

const contentionWorkers = 8

func TestMySQLLiveSessionLockScope(t *testing.T) {
	db := controlContentionFixture(t)
	condoID, dvrID, cameraID := seedLiveScope(t, db)
	expires := time.Now().UTC().Add(time.Minute)
	first := seedLiveSession(t, db, dvrID, cameraID, expires)
	second := seedLiveSession(t, db, dvrID, cameraID, expires)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	blocker, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback()
	var lockedID uint64
	if err := blocker.QueryRowContext(ctx, "SELECT id FROM dvrs WHERE id = ? FOR UPDATE", dvrID).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}
	if err := blocker.QueryRowContext(ctx, "SELECT id FROM live_stream_sessions WHERE id = ? FOR UPDATE", first).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}

	repo := livemysql.New(db)
	renew := portsmedia.LiveStreamSessionRenewParams{TTLSeconds: 120}
	freeCtx, stop := context.WithTimeout(ctx, time.Second)
	started := time.Now()
	out, err := repo.Renew(freeCtx, second, renew)
	stop()
	t.Logf("renew different session while DVR and first session are locked: %s, err=%v", time.Since(started), err)
	if err != nil || out.CondominiumID != condoID || out.ID != second || !out.ExpiresAt.After(expires) {
		t.Fatalf("renew second session: session=%+v err=%v", out, err)
	}

	if err := blocker.Commit(); err != nil {
		t.Fatal(err)
	}
	// A concurrently stopped session must stay stopped after the locking read unblocks.
	blocker, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback()
	if _, err := blocker.ExecContext(ctx, "UPDATE live_stream_sessions SET stopped_at = UTC_TIMESTAMP() WHERE id = ?", first); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := repo.Renew(ctx, first, renew)
		done <- err
	}()
	waitForControlStatements(t, ctx, db, "%FROM live_stream_sessions s%FOR UPDATE%", 1)
	if err := blocker.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("renew concurrently stopped session: %v", err)
	}
}

func TestMySQLConcurrentLoginFailures(t *testing.T) {
	db := controlContentionFixture(t)
	repo := lockoutmysql.New(db)
	for _, sameIP := range []bool{true, false} {
		name := "different IPs"
		if sameIP {
			name = "same IP"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			username := "lockout-contention-" + randomHex(t, 8)
			clearControlFixture(t, db, "DELETE FROM auth_login_lockouts WHERE username_or_email_norm = ?", username)
			now := time.Now().UTC().Truncate(time.Microsecond)
			params := func(worker int) portsiam.RegisterLoginFailureParams {
				ip := "192.0.2.1"
				if !sameIP {
					ip = fmt.Sprintf("192.0.2.%d", worker+1)
				}
				return portsiam.RegisterLoginFailureParams{
					UsernameOrEmailNorm: username, IPAddress: ip, Now: now,
					Policy: portsiam.LoginLockoutPolicy{
						Threshold: contentionWorkers + 1, WindowSeconds: 60,
						BaseLockoutSeconds: 60, MaxLockoutSeconds: 300,
					},
				}
			}
			results := runControlContenders(func(worker int) (portsiam.RegisterLoginFailureOutput, error) {
				return repo.RegisterFailure(ctx, params(worker))
			})
			for _, got := range collectControlResults(t, results) {
				if got.err == nil && got.out.LockoutTriggered {
					t.Fatalf("lockout triggered before threshold: %+v", got.out)
				}
			}

			want := uint32(1)
			keys := contentionWorkers
			if sameIP {
				want = contentionWorkers
				keys = 1
			}
			for worker := range keys {
				p := params(worker)
				got, err := repo.Get(ctx, p.UsernameOrEmailNorm, p.IPAddress)
				if err != nil || got.FailuresInWindow != want || !got.WindowStartedAt.Equal(now) {
					t.Fatalf("lockout for %s: state=%+v err=%v, want %d failures", p.IPAddress, got, err, want)
				}
			}
			if sameIP {
				triggered, err := repo.RegisterFailure(ctx, params(0))
				if err != nil || !triggered.LockoutTriggered || triggered.Lockout.LockoutLevel != 1 ||
					!triggered.Lockout.LockedUntil.Equal(now.Add(time.Minute)) {
					t.Fatalf("trigger threshold after concurrent failures: state=%+v err=%v", triggered, err)
				}
			}
		})
	}
}

func TestMySQLConcurrentLeaseAcquisition(t *testing.T) {
	db := controlContentionFixture(t)
	_, dvrID, _ := seedLiveScope(t, db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	repo := leasemysql.New(db)
	acquire := func(round string, token uint64) portslease.AcquireOrRenewParams {
		t.Helper()
		params := func(worker int) portslease.AcquireOrRenewParams {
			return portslease.AcquireOrRenewParams{
				DvrID: dvrID, EngineID: fmt.Sprintf("engine-%s-%d", round, worker),
				InstanceID: "boot-" + round, OwnerAddr: "engine:50052", TTLSeconds: 30,
			}
		}
		results := runControlContenders(func(worker int) (portslease.AcquireOrRenewOutput, error) {
			return repo.AcquireOrRenew(ctx, params(worker))
		})
		var owner portslease.AcquireOrRenewParams
		for _, got := range collectControlResults(t, results) {
			if got.err != nil {
				continue
			}
			if got.out.Lease.FencingToken != token {
				t.Fatalf("round %s: fencing token=%d, want %d", round, got.out.Lease.FencingToken, token)
			}
			switch got.out.Result {
			case portslease.AcquireOrRenewResultAcquired:
				if owner.EngineID != "" {
					t.Fatalf("round %s: multiple lease owners", round)
				}
				owner = params(got.worker)
			case portslease.AcquireOrRenewResultOwnedByOther:
			default:
				t.Fatalf("round %s: unexpected result %+v", round, got.out)
			}
		}
		if owner.EngineID == "" {
			t.Fatalf("round %s: no lease acquired", round)
		}
		return owner
	}
	t.Log("first generation")
	first := acquire("first", 1)
	released, err := repo.Release(ctx, portslease.ReleaseParams{
		DvrID: dvrID, EngineID: first.EngineID, InstanceID: first.InstanceID, FencingToken: 1,
	})
	if err != nil || released.Result != portslease.ReleaseResultReleased {
		t.Fatalf("release first generation: result=%+v err=%v", released, err)
	}

	t.Log("second generation after release")
	second := acquire("second", 2)
	staleToken := uint64(1)
	first.ExpectedFencingToken = &staleToken
	out, err := repo.AcquireOrRenew(ctx, first)
	if err != nil || out.Result != portslease.AcquireOrRenewResultFenced || out.Lease.OwnerEngineID != second.EngineID {
		t.Fatalf("renew previous generation: result=%+v err=%v", out, err)
	}
}

func TestMySQLConcurrentIdempotencyAcquisition(t *testing.T) {
	db := controlContentionFixture(t)
	repo := idempotencymysql.New(db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	scope, key := "contention."+randomHex(t, 8), "key"
	clearControlFixture(t, db, "DELETE FROM idempotency_keys WHERE scope = ?", scope)
	const requestHash = "hash"

	// Queue the contenders behind a single uncommitted, expired claim. Once
	// it commits, exactly one contender can take ownership of the key.
	blocker, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback()
	if _, err := blocker.ExecContext(ctx, `
INSERT INTO idempotency_keys (scope, idempotency_key, request_hash, owner_token, expires_at)
VALUES (?, ?, 'old-hash', 'old-owner', CURRENT_TIMESTAMP - INTERVAL 1 SECOND)
`, scope, key); err != nil {
		t.Fatal(err)
	}
	token := func(worker int) string { return fmt.Sprintf("worker-%d", worker) }
	results := runControlContenders(func(worker int) (portsid.AcquireOutput, error) {
		return repo.Acquire(ctx, scope, key, requestHash, token(worker), 60)
	})
	waitForControlStatements(t, ctx, db, "%INSERT INTO idempotency_keys%", contentionWorkers)
	if err := blocker.Commit(); err != nil {
		t.Fatal(err)
	}
	var owner string
	for _, got := range collectControlResults(t, results) {
		if got.err != nil {
			continue
		}
		switch got.out.Result {
		case portsid.AcquireResultAcquired:
			if owner != "" {
				t.Fatal("multiple contenders acquired the same key")
			}
			owner = token(got.worker)
		case portsid.AcquireResultAlreadyInProgress:
		default:
			t.Fatalf("unexpected acquire result: %+v", got.out)
		}
	}
	if owner == "" {
		t.Fatal("no contender acquired the expired key")
	}
	began, err := repo.BeginExecution(ctx, scope, key, "old-owner")
	if err != nil || began {
		t.Fatalf("previous owner began execution: began=%v err=%v", began, err)
	}
	began, err = repo.BeginExecution(ctx, scope, key, owner)
	if err != nil || !began {
		t.Fatalf("current owner could not begin execution: began=%v err=%v", began, err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE idempotency_keys SET expires_at = CURRENT_TIMESTAMP - INTERVAL 1 SECOND WHERE scope = ? AND idempotency_key = ?", scope, key); err != nil {
		t.Fatal(err)
	}
	out, err := repo.Acquire(ctx, scope, key, requestHash, "next-owner", 60)
	if err != nil || out.Result != portsid.AcquireResultOutcomeUnknown {
		t.Fatalf("expired execution was not fenced: result=%+v err=%v", out, err)
	}
	released, err := repo.Release(ctx, scope, key, owner, "lost response")
	if err != nil || released {
		t.Fatalf("release of an expired execution: released=%v err=%v", released, err)
	}

	const receiptKey = "receipt"
	out, err = repo.Acquire(ctx, scope, receiptKey, requestHash, owner, 60)
	if err != nil || out.Result != portsid.AcquireResultAcquired {
		t.Fatalf("first acquire: result=%+v err=%v", out, err)
	}
	out, err = repo.Acquire(ctx, scope, receiptKey, requestHash, owner, 60)
	if err != nil || out.Result != portsid.AcquireResultAlreadyInProgress {
		t.Fatalf("repeat acquire by the same owner: result=%+v err=%v", out, err)
	}
	began, err = repo.BeginExecution(ctx, scope, receiptKey, owner)
	if err != nil || !began {
		t.Fatalf("begin issuance execution: began=%v err=%v", began, err)
	}
	execution := domainid.ExecutionRef{Scope: scope, Key: receiptKey, OwnerToken: owner}
	if err := mysqldb.WithTx(ctx, db, func(tx *mysqldb.Tx) error {
		return idempotencymysql.RecordSecretIssuance(ctx, tx, execution, 201)
	}); err != nil {
		t.Fatal(err)
	}
	out, err = repo.Acquire(ctx, scope, receiptKey, requestHash, "next-owner", 60)
	if err != nil || out.Result != portsid.AcquireResultAlreadyCompleted {
		t.Fatalf("replay issuance receipt: result=%+v err=%v", out, err)
	}
	var receipt map[string]any
	if err := json.Unmarshal(out.Record.ResponseJSON, &receipt); err != nil ||
		receipt[domainid.ServiceAccountSecretIssued] != true || receipt["__http_status"] != float64(201) {
		t.Fatalf("receipt=%v err=%v", receipt, err)
	}
}

func controlContentionFixture(t *testing.T) *mysqldb.DB {
	t.Helper()
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires VMS_DATABASE_SMOKE_MYSQL_DSN for a migrated disposable MySQL schema")
	}
	db, err := mysqldb.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var isolation string
	if err := db.QueryRowContext(t.Context(), "SELECT @@transaction_isolation").Scan(&isolation); err != nil {
		t.Fatal(err)
	}
	if isolation != "REPEATABLE-READ" {
		t.Fatalf("fixture isolation=%s, want REPEATABLE-READ", isolation)
	}
	db.SetMaxIdleConns(contentionWorkers + 2)
	return db
}

func clearControlFixture(t *testing.T, db *mysqldb.DB, query string, args ...any) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Error(err)
		}
	})
}

type controlResult[T any] struct {
	worker  int
	out     T
	err     error
	elapsed time.Duration
}

func runControlContenders[T any](fn func(worker int) (T, error)) <-chan controlResult[T] {
	start := make(chan struct{})
	results := make(chan controlResult[T], contentionWorkers)
	for worker := range contentionWorkers {
		go func() {
			<-start
			started := time.Now()
			out, err := fn(worker)
			results <- controlResult[T]{worker: worker, out: out, err: err, elapsed: time.Since(started)}
		}()
	}
	close(start)
	return results
}

func collectControlResults[T any](t *testing.T, results <-chan controlResult[T]) []controlResult[T] {
	t.Helper()
	all := make([]controlResult[T], 0, contentionWorkers)
	durations := make([]time.Duration, 0, contentionWorkers)
	for range contentionWorkers {
		got := <-results
		if got.err != nil {
			t.Errorf("contender %d: %v", got.worker, got.err)
		}
		all = append(all, got)
		durations = append(durations, got.elapsed)
	}
	slices.Sort(durations)
	t.Logf("%d simultaneous operations, wall per operation p50=%s max=%s", len(durations), durations[len(durations)/2], durations[len(durations)-1])
	return all
}

func waitForControlStatements(t *testing.T, ctx context.Context, db *mysqldb.DB, pattern string, count int) {
	t.Helper()
	poll := time.NewTicker(5 * time.Millisecond)
	defer poll.Stop()
	for {
		var active int
		err := db.QueryRowContext(ctx, `
SELECT COUNT(*)
FROM information_schema.PROCESSLIST
WHERE ID <> CONNECTION_ID() AND DB = DATABASE() AND INFO LIKE ?
`, pattern).Scan(&active)
		if err != nil {
			t.Fatal(err)
		}
		if active >= count {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("saw %d/%d statements matching %q: %v", active, count, pattern, ctx.Err())
		case <-poll.C:
		}
	}
}
