package prometheus

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	mysqlinfra "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	prom "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Registry struct {
	registry               *prom.Registry
	grpcHandledTotal       *prom.CounterVec
	grpcHandlingSeconds    *prom.HistogramVec
	grpcAdmission          grpcAdmissionMetrics
	repositoryQuerySeconds *prom.HistogramVec
	alertWebhookTotal      *prom.CounterVec
	alertWebhookSeconds    *prom.HistogramVec
	alertSlackTotal        *prom.CounterVec
	alertSlackSeconds      *prom.HistogramVec
	alertPagerDutyTotal    *prom.CounterVec
	alertPagerDutySeconds  *prom.HistogramVec
	alertEmailTotal        *prom.CounterVec
	alertEmailSeconds      *prom.HistogramVec
}

func New(db *mysqlinfra.DB) (*Registry, error) {
	if db == nil || db.DB == nil {
		return nil, fmt.Errorf("db is required")
	}

	registry := prom.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	grpcHandledTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_database_grpc_server_handled_total",
			Help: "Total de requests gRPC tratados pelo vms-database.",
		},
		[]string{"service", "method", "code"},
	)
	grpcHandlingSeconds := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_database_grpc_server_handling_seconds",
			Help:    "Duração dos requests gRPC tratados pelo vms-database.",
			Buckets: prom.DefBuckets,
		},
		[]string{"service", "method"},
	)
	repositoryQuerySeconds := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_database_repository_query_seconds",
			Help:    "Duração das queries executadas pelos repositórios MySQL do vms-database.",
			Buckets: prom.DefBuckets,
		},
		[]string{"repository", "statement", "kind", "status"},
	)
	alertWebhookTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_database_alert_webhook_total",
			Help: "Total de eventos do dispatcher de webhook de alertas do vms-database.",
		},
		[]string{"action", "status"},
	)
	alertWebhookSeconds := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_database_alert_webhook_delivery_seconds",
			Help:    "Duração das entregas de webhook de alertas do vms-database.",
			Buckets: prom.DefBuckets,
		},
		[]string{"action", "status"},
	)
	alertSlackTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_database_alert_slack_total",
			Help: "Total de eventos do notifier Slack de alertas do vms-database.",
		},
		[]string{"status"},
	)
	alertSlackSeconds := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_database_alert_slack_delivery_seconds",
			Help:    "Duração das entregas do notifier Slack de alertas do vms-database.",
			Buckets: prom.DefBuckets,
		},
		[]string{"status"},
	)
	alertPagerDutyTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_database_alert_pagerduty_total",
			Help: "Total de eventos do notifier PagerDuty de alertas do vms-database.",
		},
		[]string{"action", "status"},
	)
	alertPagerDutySeconds := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_database_alert_pagerduty_delivery_seconds",
			Help:    "Duração das entregas do notifier PagerDuty de alertas do vms-database.",
			Buckets: prom.DefBuckets,
		},
		[]string{"action", "status"},
	)
	alertEmailTotal := prom.NewCounterVec(
		prom.CounterOpts{
			Name: "vms_database_alert_email_total",
			Help: "Total de eventos do notifier email de alertas do vms-database.",
		},
		[]string{"status"},
	)
	alertEmailSeconds := prom.NewHistogramVec(
		prom.HistogramOpts{
			Name:    "vms_database_alert_email_delivery_seconds",
			Help:    "Duração das entregas do notifier email de alertas do vms-database.",
			Buckets: prom.DefBuckets,
		},
		[]string{"status"},
	)

	registry.MustRegister(grpcHandledTotal, grpcHandlingSeconds, repositoryQuerySeconds, alertWebhookTotal, alertWebhookSeconds, alertSlackTotal, alertSlackSeconds, alertPagerDutyTotal, alertPagerDutySeconds, alertEmailTotal, alertEmailSeconds)
	registerDBStatsCollectors(registry, db.DB)

	return &Registry{
		registry:               registry,
		grpcHandledTotal:       grpcHandledTotal,
		grpcHandlingSeconds:    grpcHandlingSeconds,
		grpcAdmission:          registerGRPCAdmission(registry),
		repositoryQuerySeconds: repositoryQuerySeconds,
		alertWebhookTotal:      alertWebhookTotal,
		alertWebhookSeconds:    alertWebhookSeconds,
		alertSlackTotal:        alertSlackTotal,
		alertSlackSeconds:      alertSlackSeconds,
		alertPagerDutyTotal:    alertPagerDutyTotal,
		alertPagerDutySeconds:  alertPagerDutySeconds,
		alertEmailTotal:        alertEmailTotal,
		alertEmailSeconds:      alertEmailSeconds,
	}, nil
}

func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.registry, promhttp.HandlerOpts{})
}

func (r *Registry) UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		service, method := splitFullMethod(info.FullMethod)
		start := time.Now()

		resp, err := handler(ctx, req)

		code := status.Code(err)
		if err == nil {
			code = codes.OK
		}
		r.grpcHandledTotal.WithLabelValues(service, method, code.String()).Inc()
		r.grpcHandlingSeconds.WithLabelValues(service, method).Observe(time.Since(start).Seconds())

		return resp, err
	}
}

func (r *Registry) ObserveAlertWebhook(action string, status string, dur time.Duration) {
	if r == nil {
		return
	}
	action = strings.TrimSpace(action)
	if action == "" {
		action = "unknown"
	}
	status = strings.TrimSpace(status)
	if status == "" {
		status = "unknown"
	}
	r.alertWebhookTotal.WithLabelValues(action, status).Inc()
	if dur > 0 {
		r.alertWebhookSeconds.WithLabelValues(action, status).Observe(dur.Seconds())
	}
}

func (r *Registry) ObserveRepositoryQuery(repository string, statement string, kind string, status string, dur time.Duration) {
	if r == nil {
		return
	}
	repository = strings.TrimSpace(repository)
	statement = strings.TrimSpace(statement)
	kind = strings.TrimSpace(kind)
	status = strings.TrimSpace(status)
	if repository == "" {
		repository = "unknown"
	}
	if statement == "" {
		statement = "unknown"
	}
	if kind == "" {
		kind = "unknown"
	}
	if status == "" {
		status = "unknown"
	}
	if dur <= 0 {
		return
	}
	r.repositoryQuerySeconds.WithLabelValues(repository, statement, kind, status).Observe(dur.Seconds())
}

func (r *Registry) ObserveAlertSlack(status string, dur time.Duration) {
	if r == nil {
		return
	}
	status = strings.TrimSpace(status)
	if status == "" {
		status = "unknown"
	}
	r.alertSlackTotal.WithLabelValues(status).Inc()
	if dur > 0 {
		r.alertSlackSeconds.WithLabelValues(status).Observe(dur.Seconds())
	}
}

func (r *Registry) ObserveAlertPagerDuty(action string, status string, dur time.Duration) {
	if r == nil {
		return
	}
	action = strings.TrimSpace(action)
	status = strings.TrimSpace(status)
	if action == "" {
		action = "unknown"
	}
	if status == "" {
		status = "unknown"
	}
	r.alertPagerDutyTotal.WithLabelValues(action, status).Inc()
	if dur > 0 {
		r.alertPagerDutySeconds.WithLabelValues(action, status).Observe(dur.Seconds())
	}
}

func (r *Registry) ObserveAlertEmail(status string, dur time.Duration) {
	if r == nil {
		return
	}
	status = strings.TrimSpace(status)
	if status == "" {
		status = "unknown"
	}
	r.alertEmailTotal.WithLabelValues(status).Inc()
	if dur > 0 {
		r.alertEmailSeconds.WithLabelValues(status).Observe(dur.Seconds())
	}
}

func registerDBStatsCollectors(registry prom.Registerer, db *sql.DB) {
	statsFn := func() sql.DBStats { return db.Stats() }

	registry.MustRegister(
		prom.NewGaugeFunc(prom.GaugeOpts{
			Name: "vms_database_db_max_open_connections",
			Help: "Máximo configurado de conexões abertas do pool MySQL.",
		}, func() float64 { return float64(statsFn().MaxOpenConnections) }),
		prom.NewGaugeFunc(prom.GaugeOpts{
			Name: "vms_database_db_open_connections",
			Help: "Conexões abertas atuais do pool MySQL.",
		}, func() float64 { return float64(statsFn().OpenConnections) }),
		prom.NewGaugeFunc(prom.GaugeOpts{
			Name: "vms_database_db_in_use_connections",
			Help: "Conexões em uso do pool MySQL.",
		}, func() float64 { return float64(statsFn().InUse) }),
		prom.NewGaugeFunc(prom.GaugeOpts{
			Name: "vms_database_db_idle_connections",
			Help: "Conexões ociosas do pool MySQL.",
		}, func() float64 { return float64(statsFn().Idle) }),
		prom.NewCounterFunc(prom.CounterOpts{
			Name: "vms_database_db_wait_count_total",
			Help: "Total de esperas por conexão do pool MySQL.",
		}, func() float64 { return float64(statsFn().WaitCount) }),
		prom.NewCounterFunc(prom.CounterOpts{
			Name: "vms_database_db_wait_duration_seconds_total",
			Help: "Tempo total de espera por conexão do pool MySQL.",
		}, func() float64 { return statsFn().WaitDuration.Seconds() }),
		prom.NewCounterFunc(prom.CounterOpts{
			Name: "vms_database_db_max_idle_closed_total",
			Help: "Conexões fechadas por exceder idle no pool MySQL.",
		}, func() float64 { return float64(statsFn().MaxIdleClosed) }),
		prom.NewCounterFunc(prom.CounterOpts{
			Name: "vms_database_db_max_idle_time_closed_total",
			Help: "Conexões fechadas por exceder idle time no pool MySQL.",
		}, func() float64 { return float64(statsFn().MaxIdleTimeClosed) }),
		prom.NewCounterFunc(prom.CounterOpts{
			Name: "vms_database_db_max_lifetime_closed_total",
			Help: "Conexões fechadas por exceder lifetime no pool MySQL.",
		}, func() float64 { return float64(statsFn().MaxLifetimeClosed) }),
	)
}

func splitFullMethod(fullMethod string) (string, string) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(fullMethod), "/")
	if trimmed == "" {
		return "unknown", "unknown"
	}

	parts := strings.Split(trimmed, "/")
	if len(parts) != 2 {
		return trimmed, "unknown"
	}

	return parts[0], parts[1]
}
