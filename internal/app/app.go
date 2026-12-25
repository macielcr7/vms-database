package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/macielcr7/vms-database/internal/config"
	"github.com/macielcr7/vms-database/internal/infra/database/mysql"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

const (
	shutdownTimeout    = 10 * time.Second
	serverDrainTimeout = 8 * time.Second
)

type App struct {
	cfg                config.Config
	db                 *mysql.DB
	srv                *grpc.Server
	metricsServer      *http.Server
	readiness          *Readiness
	shutdowners        []shutdowner
	receptionRetention ReceptionRetention
}

type shutdowner interface {
	Shutdown(ctx context.Context) error
}

func New(cfg config.Config, db *mysql.DB, srv *grpc.Server, metricsServer *http.Server, shutdowners ...shutdowner) (*App, error) {
	if db == nil {
		return nil, fmt.Errorf("db is required")
	}
	if srv == nil {
		return nil, fmt.Errorf("grpc server is required")
	}
	readiness := newReadiness(db)
	healthpb.RegisterHealthServer(srv, readiness.health)
	return &App{cfg: cfg, db: db, srv: srv, metricsServer: metricsServer, readiness: readiness, shutdowners: shutdowners}, nil
}

// Readiness returns the database check shared by the HTTP and gRPC health endpoints.
func (a *App) Readiness() *Readiness {
	return a.readiness
}

// Run serves until an interrupt, termination signal, or server error.
func (a *App) Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return a.RunContext(ctx)
}

// RunContext serves until ctx is canceled or a server fails.
func (a *App) RunContext(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	runErr := a.serve(runCtx, &wg)

	cancel()
	shutdownCtx, stop := context.WithTimeout(context.Background(), shutdownTimeout)
	defer stop()
	return errors.Join(runErr, a.shutdown(shutdownCtx, &wg))
}

func (a *App) serve(ctx context.Context, wg *sync.WaitGroup) error {
	if ctx.Err() != nil {
		return nil
	}
	addr := fmt.Sprintf(":%d", a.cfg.GRPCPort)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	errCh := make(chan error, 2)

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := a.srv.Serve(lis); err != nil && status.Code(err) != codes.Canceled && !errors.Is(err, grpc.ErrServerStopped) {
			errCh <- fmt.Errorf("grpc server: %w", err)
			return
		}
		errCh <- nil
	}()

	if a.metricsServer != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("metrics server: %w", err)
				return
			}
			errCh <- nil
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		a.readiness.monitor(ctx)
	}()

	if a.receptionRetention != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runReceptionRetention(ctx, a.receptionRetention)
		}()
	}

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		return err
	}
}

func (a *App) shutdown(ctx context.Context, wg *sync.WaitGroup) error {
	a.readiness.drain()

	// Share the server drain budget so that notifications can still drain
	// before the overall deadline when a transport has to be closed.
	drainCtx, stopDrain := context.WithTimeout(ctx, serverDrainTimeout)
	defer stopDrain()

	var shutdownErr error

	stopped := make(chan struct{})
	go func() {
		a.srv.GracefulStop()
		close(stopped)
	}()

	select {
	case <-drainCtx.Done():
		// Stop can wait for GracefulStop if a handler ignores cancellation.
		go a.srv.Stop()
		shutdownErr = fmt.Errorf("drain gRPC: %w", drainCtx.Err())
	case <-stopped:
	}

	// Keep readiness and liveness visible until the gRPC drain has finished.
	if a.metricsServer != nil {
		if err := a.metricsServer.Shutdown(drainCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			shutdownErr = errors.Join(shutdownErr, fmt.Errorf("drain HTTP: %w", err))
			if err := a.metricsServer.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				shutdownErr = errors.Join(shutdownErr, fmt.Errorf("close HTTP: %w", err))
			}
		}
	}

	shutdownErr = errors.Join(shutdownErr, a.shutdownComponents(ctx))

	closed := make(chan error, 1)
	go func() {
		err := a.db.Close()
		wg.Wait()
		closed <- err
	}()
	select {
	case err := <-closed:
		return errors.Join(shutdownErr, err)
	case <-ctx.Done():
		return errors.Join(shutdownErr, ctx.Err())
	}
}

func (a *App) shutdownComponents(ctx context.Context) error {
	results := make(chan error, len(a.shutdowners))
	pending := 0
	for _, component := range a.shutdowners {
		if component == nil {
			continue
		}
		pending++
		go func() {
			results <- component.Shutdown(ctx)
		}()
	}

	var shutdownErr error
	for range pending {
		select {
		case err := <-results:
			if !errors.Is(err, context.Canceled) {
				shutdownErr = errors.Join(shutdownErr, err)
			}
		case <-ctx.Done():
			return errors.Join(shutdownErr, ctx.Err())
		}
	}

	return shutdownErr
}
