//go:build integration

package admission

import (
	"context"
	"database/sql"
	"net"
	"os"
	"testing"
	"time"

	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestServerDeadlineOnSaturatedMySQLPool(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires a disposable MySQL fixture")
	}
	db, err := mysqldb.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var held []*sql.Conn
	t.Cleanup(func() {
		for _, conn := range held {
			_ = conn.Close()
		}
	})
	for range db.Stats().MaxOpenConnections {
		conn, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	before := db.Stats()
	if before.InUse != before.MaxOpenConnections {
		t.Fatalf("pool in use=%d max=%d", before.InUse, before.MaxOpenConnections)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer(grpc.UnaryInterceptor(New(nil).Unary))
	leasepb.RegisterVmsDatabaseLeaseServiceServer(server, &queryLeaseServer{db: db})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	cc, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })

	client := leasepb.NewVmsDatabaseLeaseServiceClient(cc)
	start := time.Now()
	_, err = client.GetDvrLease(t.Context(), &leasepb.GetDvrLeaseRequest{DvrId: 1})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("RPC without deadline on a full pool = %v", err)
	}
	after := db.Stats()
	if after.WaitCount <= before.WaitCount || after.WaitDuration <= before.WaitDuration {
		t.Fatalf("pool wait counters: before=%+v after=%+v", before, after)
	}
	t.Logf("server deadline after %s, pool wait count delta=%d, wait duration delta=%s", time.Since(start), after.WaitCount-before.WaitCount, after.WaitDuration-before.WaitDuration)
	if err := held[0].Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetDvrLease(t.Context(), &leasepb.GetDvrLeaseRequest{DvrId: 1}); err != nil {
		t.Fatalf("capacity was not reused after deadline: %v", err)
	}
}

type queryLeaseServer struct {
	leasepb.UnimplementedVmsDatabaseLeaseServiceServer
	db *mysqldb.DB
}

func (s *queryLeaseServer) GetDvrLease(ctx context.Context, _ *leasepb.GetDvrLeaseRequest) (*leasepb.GetDvrLeaseResponse, error) {
	var one int
	if err := s.db.QueryRowContext(ctx, "SELECT 1").Scan(&one); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &leasepb.GetDvrLeaseResponse{}, nil
}
