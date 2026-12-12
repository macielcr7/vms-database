package app

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/macielcr7/vms-database/internal/config"
	"github.com/macielcr7/vms-database/internal/infra/api/http/observability"
	"github.com/macielcr7/vms-database/internal/infra/database/mysql"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func TestNew_RequiresDB(t *testing.T) {
	_, err := New(config.Config{GRPCPort: 50051, MetricsPort: 9101, MySQLDSN: "x"}, nil, grpc.NewServer(), nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestNew_RequiresServer(t *testing.T) {
	db := &mysql.DB{}
	_, err := New(config.Config{GRPCPort: 50051, MetricsPort: 9101, MySQLDSN: "x"}, db, nil, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestReadinessTracksMySQLForGRPC(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	var mysqlPaused atomic.Bool
	readiness := newReadiness(pingFunc(func(ctx context.Context) error {
		if mysqlPaused.Load() {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}))
	defer readiness.drain()
	srv := grpc.NewServer()
	healthpb.RegisterHealthServer(srv, readiness.health)
	var wg sync.WaitGroup
	client := startTestGRPC(t, srv, &wg)

	watch, err := client.Watch(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	wantHealthStatus(t, watch, healthpb.HealthCheckResponse_NOT_SERVING)

	go readiness.monitor(ctx)
	wantHealthStatus(t, watch, healthpb.HealthCheckResponse_SERVING)

	mysqlPaused.Store(true)
	wantHealthStatus(t, watch, healthpb.HealthCheckResponse_NOT_SERVING)
	check, err := client.Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil || check.GetStatus() != healthpb.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("Check while MySQL paused = %v, %v", check, err)
	}

	mysqlPaused.Store(false)
	wantHealthStatus(t, watch, healthpb.HealthCheckResponse_SERVING)

	readiness.drain()
	wantHealthStatus(t, watch, healthpb.HealthCheckResponse_NOT_SERVING)
	if _, err := watch.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("Watch after drain error = %v, want EOF", err)
	}
}

func TestShutdownDrainsGRPCWhileHTTPIsUnready(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	release, finishRPC := context.WithCancel(ctx)
	defer finishRPC()
	inFlight := make(chan struct{})
	srv := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		close(inFlight)
		select {
		case <-release.Done():
			return handler(ctx, req)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}))

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectClose()
	metricsServer := &http.Server{}
	notifierStopped := make(chan struct{})
	a, err := New(config.Config{}, &mysql.DB{DB: db}, srv, metricsServer, shutdownFunc(func(ctx context.Context) error {
		defer close(notifierStopped)
		return db.PingContext(ctx)
	}))
	if err != nil {
		t.Fatal(err)
	}
	metricsServer.Handler, err = observability.NewHandler(http.NotFoundHandler(), a.Readiness())
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	client := startTestGRPC(t, srv, &wg)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer metricsServer.Close()
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = metricsServer.Serve(listener)
	}()

	url := "http://" + listener.Addr().String()
	wantHTTPStatus(t, ctx, url+"/readyz", http.StatusOK)
	rpcDone := make(chan error, 1)
	go func() {
		_, err := client.Check(ctx, &healthpb.HealthCheckRequest{})
		rpcDone <- err
	}()
	select {
	case <-inFlight:
	case <-ctx.Done():
		t.Fatal("RPC did not start")
	}

	runDone := make(chan error, 1)
	go func() {
		runDone <- a.shutdown(ctx, &wg)
	}()
	select {
	case <-a.readiness.health.watchCtx.Done():
	case <-ctx.Done():
		t.Fatal("readiness did not enter drain")
	}

	wantHTTPStatus(t, ctx, url+"/readyz", http.StatusServiceUnavailable)
	wantHTTPStatus(t, ctx, url+"/healthz", http.StatusOK)
	select {
	case <-notifierStopped:
		t.Fatal("notifier stopped before the in-flight RPC finished")
	default:
	}

	finishRPC()
	if err := <-rpcDone; err != nil {
		t.Fatalf("in-flight RPC error: %v", err)
	}
	if err := <-runDone; err != nil {
		t.Fatalf("shutdown error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestShutdownForcesBlockedRPCAtDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	release, finishRPC := context.WithCancel(ctx)
	defer finishRPC()
	inFlight := make(chan struct{})
	srv := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		close(inFlight)
		<-release.Done()
		return handler(ctx, req)
	}))

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectClose()
	a, err := New(config.Config{}, &mysql.DB{DB: db}, srv, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	client := startTestGRPC(t, srv, &wg)
	rpcDone := make(chan error, 1)
	go func() {
		_, err := client.Check(ctx, &healthpb.HealthCheckRequest{})
		rpcDone <- err
	}()
	select {
	case <-inFlight:
	case <-ctx.Done():
		t.Fatal("RPC did not start")
	}

	stopCtx, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	runDone := make(chan error, 1)
	go func() {
		runDone <- a.shutdown(stopCtx, &wg)
	}()
	select {
	case err := <-runDone:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("shutdown error = %v, want deadline exceeded", err)
		}
	case <-ctx.Done():
		t.Fatal("shutdown blocked on the RPC")
	}
	if err := <-rpcDone; status.Code(err) != codes.Unavailable {
		t.Fatalf("forced RPC error = %v, want Unavailable", err)
	}
}

type pingFunc func(context.Context) error

func (f pingFunc) PingContext(ctx context.Context) error { return f(ctx) }

type shutdownFunc func(context.Context) error

func (f shutdownFunc) Shutdown(ctx context.Context) error { return f(ctx) }

func startTestGRPC(t *testing.T, srv *grpc.Server, wg *sync.WaitGroup) healthpb.HealthClient {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = srv.Serve(listener)
	}()
	conn, err := grpc.NewClient("passthrough:///database", grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
		return listener.DialContext(ctx)
	}), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		srv.Stop()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		srv.Stop()
	})
	return healthpb.NewHealthClient(conn)
}

func wantHealthStatus(t *testing.T, watch healthpb.Health_WatchClient, want healthpb.HealthCheckResponse_ServingStatus) {
	t.Helper()
	got, err := watch.Recv()
	if err != nil || got.GetStatus() != want {
		t.Fatalf("Watch response = %v, %v, want %v", got, err, want)
	}
}

func wantHTTPStatus(t *testing.T, ctx context.Context, url string, want int) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s status = %d, want %d", url, resp.StatusCode, want)
	}
}
