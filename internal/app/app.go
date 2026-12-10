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
	"google.golang.org/grpc/status"
)

type App struct {
	cfg           config.Config
	db            *mysql.DB
	srv           *grpc.Server
	metricsServer *http.Server
	shutdowners   []shutdowner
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
	return &App{cfg: cfg, db: db, srv: srv, metricsServer: metricsServer, shutdowners: shutdowners}, nil
}

func (a *App) Run() error {
	addr := fmt.Sprintf(":%d", a.cfg.GRPCPort)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	errCh := make(chan error, 2)
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := a.srv.Serve(lis); err != nil {
			if status.Code(err) == codes.Canceled || err == grpc.ErrServerStopped {
				return
			}
			errCh <- fmt.Errorf("grpc server: %w", err)
		}
	}()

	if a.metricsServer != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := a.metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("metrics server: %w", err)
			}
		}()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return a.shutdown(ctx, &wg)
	case err := <-errCh:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.shutdown(ctx, &wg)
		return err
	}
}

func (a *App) shutdown(ctx context.Context, wg *sync.WaitGroup) error {
	var shutdownErr error

	if a.metricsServer != nil {
		if err := a.metricsServer.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, context.Canceled) {
			shutdownErr = errors.Join(shutdownErr, err)
		}
	}

	stopped := make(chan struct{})
	go func() {
		a.srv.GracefulStop()
		close(stopped)
	}()

	select {
	case <-ctx.Done():
		a.srv.Stop()
		shutdownErr = errors.Join(shutdownErr, ctx.Err())
	case <-stopped:
	}

	wg.Wait()

	for _, component := range a.shutdowners {
		if component == nil {
			continue
		}
		if err := component.Shutdown(ctx); err != nil && !errors.Is(err, context.Canceled) {
			shutdownErr = errors.Join(shutdownErr, err)
		}
	}

	if err := a.db.Close(); err != nil {
		shutdownErr = errors.Join(shutdownErr, err)
	}

	return shutdownErr
}
