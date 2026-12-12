package app

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/macielcr7/vms-database/internal/infra/api/http/observability"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

const readinessProbeInterval = time.Second

var errDraining = errors.New("server is draining")

type databasePinger interface {
	PingContext(ctx context.Context) error
}

// Readiness checks the database until the process starts draining.
type Readiness struct {
	db          databasePinger
	draining    atomic.Bool
	health      *grpcHealthServer
	stopWatches context.CancelFunc
}

func newReadiness(db databasePinger) *Readiness {
	server := health.NewServer()
	server.SetServingStatus("", healthpb.HealthCheckResponse_NOT_SERVING)
	watchCtx, stopWatches := context.WithCancel(context.Background())
	return &Readiness{
		db:          db,
		health:      &grpcHealthServer{Server: server, watchCtx: watchCtx},
		stopWatches: stopWatches,
	}
}

// PingContext reports whether the service can use MySQL within the caller's deadline.
func (r *Readiness) PingContext(ctx context.Context) error {
	if r.draining.Load() {
		return errDraining
	}
	err := r.db.PingContext(ctx)
	if r.draining.Load() {
		return errDraining
	}
	return err
}

func (r *Readiness) monitor(ctx context.Context) {
	ticker := time.NewTicker(readinessProbeInterval)
	defer ticker.Stop()

	current := healthpb.HealthCheckResponse_NOT_SERVING
	for ctx.Err() == nil {
		probeCtx, cancel := context.WithTimeout(ctx, observability.ReadinessTimeout)
		next := healthpb.HealthCheckResponse_NOT_SERVING
		if err := r.PingContext(probeCtx); err == nil && probeCtx.Err() == nil {
			next = healthpb.HealthCheckResponse_SERVING
		}
		cancel()

		if next != current && ctx.Err() == nil {
			r.health.SetServingStatus("", next)
			current = next
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (r *Readiness) drain() {
	r.draining.Store(true)
	r.health.Shutdown()
	r.stopWatches()
}

type grpcHealthServer struct {
	*health.Server
	watchCtx context.Context
}

func (s *grpcHealthServer) Watch(req *healthpb.HealthCheckRequest, stream healthpb.Health_WatchServer) error {
	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()
	stop := context.AfterFunc(s.watchCtx, cancel)
	defer stop()

	watch := &healthWatchStream{Health_WatchServer: stream, ctx: ctx}
	watchErr := s.Server.Watch(req, watch)
	if s.watchCtx.Err() == nil || stream.Context().Err() != nil {
		return watchErr
	}

	// A watch can exit on cancellation before seeing the final status update.
	// Send that update on the original stream before letting the RPC finish.
	final, err := s.Check(stream.Context(), req)
	if err != nil {
		final = &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVICE_UNKNOWN}
	}
	if final.GetStatus() != watch.lastSent {
		return stream.Send(final)
	}
	return nil
}

type healthWatchStream struct {
	healthpb.Health_WatchServer
	ctx      context.Context
	lastSent healthpb.HealthCheckResponse_ServingStatus
}

func (s *healthWatchStream) Context() context.Context {
	return s.ctx
}

func (s *healthWatchStream) Send(response *healthpb.HealthCheckResponse) error {
	if err := s.Health_WatchServer.Send(response); err != nil {
		return err
	}
	s.lastSent = response.GetStatus()
	return nil
}
