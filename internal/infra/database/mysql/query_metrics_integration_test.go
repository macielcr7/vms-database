//go:build integration

package mysql

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

type recordedQuery struct {
	repository string
	statement  string
	kind       string
	status     string
	duration   time.Duration
}

type recordingQueryObserver struct {
	last recordedQuery
}

func (o *recordingQueryObserver) ObserveRepositoryQuery(repository, statement, kind, status string, duration time.Duration) {
	o.last = recordedQuery{
		repository: repository, statement: statement, kind: kind, status: status, duration: duration,
	}
}

func TestQueryRowMeasuresMySQLExecutionAndPoolWait(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires the disposable MySQL smoke fixture")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := OpenContext(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	observer := &recordingQueryObserver{}
	db.SetQueryObserver(observer)
	queries := db.WithRepository("query_metrics_test")
	verify := func(wantStatus string) {
		t.Helper()
		got := observer.last
		if got.repository != "query_metrics_test" || got.statement != "select" ||
			got.kind != "query_row" || got.status != wantStatus || got.duration < 75*time.Millisecond {
			t.Fatalf("observation = %+v, want 80 ms query_row %s", got, wantStatus)
		}
		t.Logf("%s observed %v", got.status, got.duration)
	}

	var value int
	if err := queries.QueryRowContext(ctx, "SELECT SLEEP(?)", 0.08).Scan(&value); err != nil {
		t.Fatal(err)
	}
	verify("ok")

	tx, err := queries.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	observer.last = recordedQuery{}
	if err := tx.QueryRowContext(ctx, "SELECT SLEEP(?)", 0.08).Scan(&value); err != nil {
		t.Fatal(err)
	}
	verify("ok")
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(1)
	held, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	observer.last = recordedQuery{}
	queryCtx, cancelQuery := context.WithTimeout(ctx, 80*time.Millisecond)
	defer cancelQuery()
	err = queries.QueryRowContext(queryCtx, "SELECT ?", 1).Scan(&value)
	if !errors.Is(err, context.DeadlineExceeded) || db.Stats().WaitCount == 0 {
		t.Fatalf("pool wait: expected deadline and a pool wait, got %v", err)
	}
	verify("error")
}
