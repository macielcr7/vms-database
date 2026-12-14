package prometheus

import (
	"context"

	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	prom "github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/stats"
)

type grpcAdmissionMetrics struct {
	inFlight      *prom.GaugeVec
	queued        *prom.GaugeVec
	rejected      *prom.CounterVec
	responseBytes *prom.HistogramVec
}

func registerGRPCAdmission(registry *prom.Registry) grpcAdmissionMetrics {
	classLabel := []string{"class"}
	m := grpcAdmissionMetrics{
		inFlight: prom.NewGaugeVec(prom.GaugeOpts{
			Name: "vms_database_grpc_server_in_flight",
			Help: "RPCs gRPC em execução na capacidade reservada para cada classe.",
		}, classLabel),
		queued: prom.NewGaugeVec(prom.GaugeOpts{
			Name: "vms_database_grpc_server_queued",
			Help: "RPCs gRPC aguardando capacidade por classe.",
		}, classLabel),
		rejected: prom.NewCounterVec(prom.CounterOpts{
			Name: "vms_database_grpc_server_admission_rejected_total",
			Help: "RPCs gRPC rejeitados porque a fila da classe estava cheia.",
		}, classLabel),
		responseBytes: prom.NewHistogramVec(prom.HistogramOpts{
			Name:    "vms_database_grpc_server_response_bytes",
			Help:    "Tamanho em bytes dos payloads gRPC enviados, antes da compressão.",
			Buckets: prom.ExponentialBuckets(256, 4, 8),
		}, classLabel),
	}
	registry.MustRegister(m.inFlight, m.queued, m.rejected, m.responseBytes)
	return m
}

// AddGRPCInFlight adjusts the count of admitted handlers.
func (r *Registry) AddGRPCInFlight(class admission.Class, delta int) {
	r.grpcAdmission.inFlight.WithLabelValues(string(class)).Add(float64(delta))
}

// AddGRPCQueued adjusts the count of callers waiting for admission.
func (r *Registry) AddGRPCQueued(class admission.Class, delta int) {
	r.grpcAdmission.queued.WithLabelValues(string(class)).Add(float64(delta))
}

// RejectGRPCAdmission records a rejection due to a full queue.
func (r *Registry) RejectGRPCAdmission(class admission.Class) {
	r.grpcAdmission.rejected.WithLabelValues(string(class)).Inc()
}

type rpcClassKey struct{}

type grpcPayloadStats struct {
	responseBytes *prom.HistogramVec
}

// GRPCPayloadStats measures sent response bytes without re-encoding messages.
func (r *Registry) GRPCPayloadStats() stats.Handler {
	return grpcPayloadStats{responseBytes: r.grpcAdmission.responseBytes}
}

func (s grpcPayloadStats) TagRPC(ctx context.Context, info *stats.RPCTagInfo) context.Context {
	return context.WithValue(ctx, rpcClassKey{}, admission.Classify(info.FullMethodName))
}

func (s grpcPayloadStats) HandleRPC(ctx context.Context, event stats.RPCStats) {
	if payload, ok := event.(*stats.OutPayload); ok {
		class, _ := ctx.Value(rpcClassKey{}).(admission.Class)
		s.responseBytes.WithLabelValues(string(class)).Observe(float64(payload.Length))
	}
}

func (grpcPayloadStats) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context {
	return ctx
}

func (grpcPayloadStats) HandleConn(context.Context, stats.ConnStats) {}
