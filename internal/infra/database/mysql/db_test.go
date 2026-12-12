package mysql

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOpen_InvalidDSN(t *testing.T) {
	_, err := Open("invalid")
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestOpenContextCancelsAnUnresponsiveHandshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	opened := make(chan error, 1)
	go func() {
		db, err := OpenContext(ctx, "user:pass@tcp("+listener.Addr().String()+")/vms")
		if db != nil {
			_ = db.Close()
		}
		opened <- err
	}()

	if err := listener.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cancel()
	select {
	case err := <-opened:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("OpenContext returned %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("OpenContext did not stop after canceling a stalled handshake")
	}
}

func TestOpenConfiguresEveryPhysicalConnection(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("VMS_DATABASE_SMOKE_MYSQL_DSN is required for the MySQL smoke")
	}
	separator := "?"
	if strings.Contains(dsn[strings.LastIndex(dsn, "/")+1:], "?") {
		separator = "&"
	}
	// The service schema uses utf8mb4 even if an existing DSN overrides the session.
	dsn += separator + "charset=latin1&collation=latin1_swedish_ci&collation_connection=latin1_swedish_ci"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := OpenContext(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	verifyConnection := func(conn *sql.Conn) int64 {
		t.Helper()
		const original = "Câmera – 📹"
		const query = `SELECT CONNECTION_ID(), @@character_set_client, @@character_set_connection,
			@@character_set_results, @@collation_connection, ?`
		var id int64
		var client, connection, results, collation, roundTrip string
		if err := conn.QueryRowContext(ctx, query, original).Scan(&id, &client, &connection, &results, &collation, &roundTrip); err != nil {
			t.Fatal(err)
		}
		if client != "utf8mb4" || connection != "utf8mb4" || results != "utf8mb4" ||
			collation != "utf8mb4_unicode_ci" || roundTrip != original {
			t.Fatalf("connection %d has %q/%q/%q/%q and returned %q", id, client, connection, results, collation, roundTrip)
		}
		return id
	}

	ids := make(map[int64]bool, db.Stats().MaxOpenConnections)
	conns := make([]*sql.Conn, 0, db.Stats().MaxOpenConnections)
	for i := 0; i < cap(conns); i++ {
		conn, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conns = append(conns, conn)
		id := verifyConnection(conn)
		if ids[id] {
			t.Fatalf("connection %d was reused while reserved", id)
		}
		ids[id] = true
	}

	db.SetMaxIdleConns(0)
	for _, conn := range conns {
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
	replacement, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer replacement.Close()
	if id := verifyConnection(replacement); ids[id] {
		t.Fatalf("expected a new physical connection, found %d", id)
	}
}
