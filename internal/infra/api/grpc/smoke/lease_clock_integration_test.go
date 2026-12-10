//go:build integration

package smoke_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
)

func TestSmoke_VmsDatabaseLeaseClockAfterLock(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires direct access to the disposable MySQL fixture")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	client, catalog := newSmokeLeaseClients(t)
	dvrID := createSmokeDvrForLease(t, catalog, "lease-clock")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	acquire := &leasepb.AcquireOrRenewDvrLeaseRequest{
		DvrId: dvrID, EngineId: "vms-engine-clock", InstanceId: "boot-clock",
		OwnerAddr: "vms-engine-clock:50052", TtlSeconds: 15,
	}
	first, err := client.AcquireOrRenewDvrLease(ctx, acquire)
	if err != nil || first.GetStatus() != leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_ACQUIRED {
		t.Fatalf("acquire: %v %v", first, err)
	}
	token := first.GetLease().GetFencingToken()
	acquire.ExpectedFencingToken = &token

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	var lockedID uint64
	if err := tx.QueryRowContext(ctx, "SELECT dvr_id FROM dvr_engine_leases WHERE dvr_id = ? FOR UPDATE", dvrID).Scan(&lockedID); err != nil {
		t.Fatal(err)
	}

	type result struct {
		response *leasepb.AcquireOrRenewDvrLeaseResponse
		err      error
	}
	done := make(chan result, 1)
	go func() {
		response, err := client.AcquireOrRenewDvrLease(ctx, acquire)
		done <- result{response: response, err: err}
	}()
	if err := waitForLeaseLockQuery(ctx, db); err != nil {
		t.Fatal(err)
	}
	var beforeUnlock time.Time
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6)").Scan(&beforeUnlock); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil || got.response.GetStatus() != leasepb.AcquireOrRenewDvrLeaseStatus_ACQUIRE_OR_RENEW_DVR_LEASE_STATUS_RENEWED {
		t.Fatalf("renew: %v %v", got.response, got.err)
	}
	item := got.response.GetLease()
	if item.GetFencingToken() != token || item.GetLastRenewedAt().AsTime().Before(beforeUnlock) ||
		item.GetRemainingTtlSeconds() != 15 {
		t.Fatalf("renewed lease=%v time before unlocking=%v", item, beforeUnlock)
	}
}

func waitForLeaseLockQuery(ctx context.Context, db *sql.DB) error {
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	for {
		rows, err := db.QueryContext(ctx, "SHOW FULL PROCESSLIST")
		if err != nil {
			return err
		}
		var waiting bool
		for rows.Next() {
			var id, elapsed uint64
			var user, host, schema, command, state, query sql.NullString
			if err := rows.Scan(&id, &user, &host, &schema, &command, &elapsed, &state, &query); err != nil {
				_ = rows.Close()
				return err
			}
			s := strings.ToUpper(query.String)
			if strings.Contains(s, "FROM DVR_ENGINE_LEASES") && strings.Contains(s, "FOR UPDATE") {
				waiting = true
				break
			}
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil || waiting {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-poll.C:
		}
	}
}
