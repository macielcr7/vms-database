package prometheus

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	mysqlinfra "github.com/macielcr7/vms-database/internal/infra/database/mysql"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/grpc"
	"google.golang.org/grpc/stats"
)

func TestNew_RequiresDB(t *testing.T) {
	_, err := New(nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestUnaryServerInterceptor_RecordsHandledRequest(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	interceptor := registry.UnaryServerInterceptor()
	_, err = interceptor(context.Background(), struct{}{}, &grpc.UnaryServerInfo{
		FullMethod: "/database.catalog.VmsDatabaseCatalogService/ListDvrs",
	}, func(context.Context, any) (any, error) {
		return struct{}{}, nil
	})
	if err != nil {
		t.Fatalf("interceptor err=%v", err)
	}

	metricFamilies, err := registry.registry.Gather()
	if err != nil {
		t.Fatalf("Gather() err=%v", err)
	}

	counter := findMetricFamily(t, metricFamilies, "vms_database_grpc_server_handled_total")
	if !hasCounterMetric(counter, map[string]string{
		"service": "database.catalog.VmsDatabaseCatalogService",
		"method":  "ListDvrs",
		"code":    "OK",
	}, 1) {
		t.Fatalf("expected handled counter with labels service/method/code=OK")
	}
}

func TestGRPCAdmissionMetricsRecordClassAndResponseBytes(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatal(err)
	}
	registry.AddGRPCInFlight(admission.Bulk, 1)
	registry.AddGRPCQueued(admission.Bulk, 1)
	registry.RejectGRPCAdmission(admission.Bulk)
	handler := registry.GRPCPayloadStats()
	ctx := handler.TagRPC(t.Context(), &stats.RPCTagInfo{FullMethodName: mediapb.VmsDatabaseMediaService_ListBulkOperationJobItems_FullMethodName})
	handler.HandleRPC(ctx, &stats.OutPayload{Length: 1024})
	families, err := registry.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vms_database_grpc_server_in_flight", "vms_database_grpc_server_queued"} {
		metric := findMetricFamily(t, families, name).GetMetric()[0]
		if !hasLabels(metric, map[string]string{"class": "bulk"}) || metric.GetGauge().GetValue() != 1 {
			t.Fatalf("%s = %v", name, metric)
		}
	}
	if !hasCounterMetric(findMetricFamily(t, families, "vms_database_grpc_server_admission_rejected_total"), map[string]string{"class": "bulk"}, 1) {
		t.Fatal("bulk rejection was not recorded")
	}
	response := findMetricFamily(t, families, "vms_database_grpc_server_response_bytes").GetMetric()[0]
	if !hasLabels(response, map[string]string{"class": "bulk"}) || response.GetHistogram().GetSampleSum() != 1024 {
		t.Fatalf("bulk response bytes = %v", response)
	}
}

func TestObserveAlertWebhook_RecordsCounter(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	registry.ObserveAlertWebhook("opened", "sent", time.Second)

	metricFamilies, err := registry.registry.Gather()
	if err != nil {
		t.Fatalf("Gather() err=%v", err)
	}

	counter := findMetricFamily(t, metricFamilies, "vms_database_alert_webhook_total")
	if !hasCounterMetric(counter, map[string]string{"action": "opened", "status": "sent"}, 1) {
		t.Fatalf("expected alert webhook counter")
	}
}

func TestObserveRepositoryQuery_RecordsHistogram(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	registry.ObserveRepositoryQuery("catalog_dvr", "select_dvrs", "query", "ok", time.Second)

	metricFamilies, err := registry.registry.Gather()
	if err != nil {
		t.Fatalf("Gather() err=%v", err)
	}

	histogram := findMetricFamily(t, metricFamilies, "vms_database_repository_query_seconds")
	if !hasHistogramMetric(histogram, map[string]string{
		"repository": "catalog_dvr",
		"statement":  "select_dvrs",
		"kind":       "query",
		"status":     "ok",
	}, 1) {
		t.Fatalf("expected repository query histogram")
	}
}

func TestObserveAlertSlack_RecordsCounter(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	registry.ObserveAlertSlack("sent", time.Second)

	metricFamilies, err := registry.registry.Gather()
	if err != nil {
		t.Fatalf("Gather() err=%v", err)
	}

	counter := findMetricFamily(t, metricFamilies, "vms_database_alert_slack_total")
	if !hasCounterMetric(counter, map[string]string{"status": "sent"}, 1) {
		t.Fatalf("expected alert slack counter")
	}
}

func TestObserveAlertPagerDuty_RecordsCounter(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	registry.ObserveAlertPagerDuty("trigger", "sent", time.Second)

	metricFamilies, err := registry.registry.Gather()
	if err != nil {
		t.Fatalf("Gather() err=%v", err)
	}

	counter := findMetricFamily(t, metricFamilies, "vms_database_alert_pagerduty_total")
	if !hasCounterMetric(counter, map[string]string{"action": "trigger", "status": "sent"}, 1) {
		t.Fatalf("expected alert pagerduty counter")
	}
}

func TestObserveAlertEmail_RecordsCounter(t *testing.T) {
	registry, err := New(&mysqlinfra.DB{DB: &sql.DB{}})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	registry.ObserveAlertEmail("sent", time.Second)

	metricFamilies, err := registry.registry.Gather()
	if err != nil {
		t.Fatalf("Gather() err=%v", err)
	}

	counter := findMetricFamily(t, metricFamilies, "vms_database_alert_email_total")
	if !hasCounterMetric(counter, map[string]string{"status": "sent"}, 1) {
		t.Fatalf("expected alert email counter")
	}
}

func findMetricFamily(t *testing.T, families []*dto.MetricFamily, name string) *dto.MetricFamily {
	t.Helper()
	for _, family := range families {
		if family.GetName() == name {
			return family
		}
	}
	t.Fatalf("metric family %q not found", name)
	return nil
}

func hasCounterMetric(family *dto.MetricFamily, labels map[string]string, value float64) bool {
	for _, metric := range family.GetMetric() {
		if metric.GetCounter() == nil || metric.GetCounter().GetValue() != value {
			continue
		}
		if hasLabels(metric, labels) {
			return true
		}
	}
	return false
}

func hasHistogramMetric(family *dto.MetricFamily, labels map[string]string, count uint64) bool {
	for _, metric := range family.GetMetric() {
		if metric.GetHistogram() == nil || metric.GetHistogram().GetSampleCount() != count {
			continue
		}
		if hasLabels(metric, labels) {
			return true
		}
	}
	return false
}

func hasLabels(metric *dto.Metric, labels map[string]string) bool {
	if len(metric.GetLabel()) != len(labels) {
		return false
	}
	for _, pair := range metric.GetLabel() {
		if labels[pair.GetName()] != pair.GetValue() {
			return false
		}
	}
	return true
}
