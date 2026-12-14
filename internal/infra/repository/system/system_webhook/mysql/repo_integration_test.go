//go:build integration

package mysql

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestWebhookEndpointDeliverySummaryMySQL(t *testing.T) {
	dsn := os.Getenv("VMS_DATABASE_SMOKE_MYSQL_DSN")
	if dsn == "" {
		t.Skip("requires direct access to the disposable MySQL fixture")
	}
	db, err := mysqldb.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	repo := New(db)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	cutoff := now.Add(-24 * time.Hour)
	if _, err := db.ExecContext(ctx, "SET timestamp = ?", now.Unix()); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("summary-%d-", time.Now().UnixNano())
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanup, "DELETE FROM system_webhook_deliveries WHERE endpoint_name LIKE ?", prefix+"%"); err != nil {
			t.Error(err)
		}
		if _, err := db.ExecContext(cleanup, "DELETE FROM system_webhook_endpoints WHERE name LIKE ?", prefix+"%"); err != nil {
			t.Error(err)
		}
	})
	create := func(name string, status domainsystem.WebhookEndpointStatus) domainsystem.WebhookEndpoint {
		t.Helper()
		endpoint, err := repo.CreateWebhookEndpoint(ctx, domainsystem.WebhookEndpointParams{
			Name: prefix + name, URL: "https://fixture.invalid", Status: status,
			TimeoutSeconds: 5, RetryBackoffSeconds: 5, MinSeverity: domainsystem.AlertSeverity("low"),
		})
		if err != nil {
			t.Fatal(err)
		}
		return endpoint
	}
	record := func(endpoint *domainsystem.WebhookEndpoint, status domainsystem.WebhookDeliveryStatus, attemptedAt time.Time, errorMessage *string) domainsystem.WebhookDelivery {
		t.Helper()
		params := portssystem.RecordWebhookDeliveryParams{
			EndpointName: prefix + "environment", EndpointURL: "https://fixture.invalid",
			EndpointScope: domainsystem.WebhookDeliveryScopeEnvironment,
			AlertID:       1, WebhookEvent: "fixture", Status: status, AttemptedAt: attemptedAt, ErrorMessage: errorMessage,
		}
		if endpoint != nil {
			params.EndpointID, params.EndpointName, params.EndpointScope = &endpoint.ID, endpoint.Name, domainsystem.WebhookDeliveryScopeManaged
		}
		delivery, err := repo.RecordWebhookDelivery(ctx, params)
		if err != nil {
			t.Fatal(err)
		}
		return delivery
	}
	active, inactive := domainsystem.WebhookEndpointStatusActive, domainsystem.WebhookEndpointStatusInactive
	failed, success := domainsystem.WebhookDeliveryStatusFailed, domainsystem.WebhookDeliveryStatusSuccess
	mixed := create("mixed", active)
	old := create("old", inactive)
	empty := create("empty", active)
	deleted := create("deleted", active)
	for _, endpoint := range []domainsystem.WebhookEndpoint{mixed, old, empty, deleted} {
		if endpoint.SuccessCount24h != 0 || endpoint.FailedCount24h != 0 || endpoint.LastDeliveryStatus != nil || endpoint.LastDeliveryAttemptedAt != nil || endpoint.LastErrorMessage != nil {
			t.Fatalf("created endpoint has a delivery summary: %+v", endpoint)
		}
	}

	record(&mixed, success, cutoff, nil)
	record(&mixed, failed, now, nil)
	record(&mixed, success, now, nil)
	record(&mixed, success, cutoff.Add(-time.Second), nil)
	lastError := "recorded later at the same attempted timestamp"
	last := record(&mixed, failed, cutoff.Add(-time.Second), &lastError)
	mixed.SuccessCount24h, mixed.FailedCount24h = 2, 1
	mixed.LastDeliveryStatus, mixed.LastDeliveryAttemptedAt, mixed.LastErrorMessage = &last.Status, &last.AttemptedAt, &lastError
	mixed.UpdatedAt = now.Add(time.Second)
	if _, err := db.ExecContext(ctx, "UPDATE system_webhook_endpoints SET updated_at = ? WHERE id = ?", mixed.UpdatedAt, mixed.ID); err != nil {
		t.Fatal(err)
	}
	oldLast := record(&old, success, cutoff.Add(-time.Hour), nil)
	old.LastDeliveryStatus, old.LastDeliveryAttemptedAt = &oldLast.Status, &oldLast.AttemptedAt
	record(nil, success, now, nil)
	record(&deleted, failed, now, nil)
	if removed, err := repo.DeleteWebhookEndpoint(ctx, deleted.ID); err != nil || !removed {
		t.Fatalf("delete detached endpoint = %t, %v", removed, err)
	}

	for _, test := range []struct {
		name   string
		status *domainsystem.WebhookEndpointStatus
		want   []domainsystem.WebhookEndpoint
	}{
		{name: "all", want: []domainsystem.WebhookEndpoint{mixed, empty, old}},
		{name: "active", status: &active, want: []domainsystem.WebhookEndpoint{mixed, empty}},
		{name: "inactive", status: &inactive, want: []domainsystem.WebhookEndpoint{old}},
	} {
		t.Run(test.name, func(t *testing.T) {
			items, err := repo.ListWebhookEndpoints(ctx, portssystem.ListWebhookEndpointsFilter{Status: test.status})
			if err != nil {
				t.Fatal(err)
			}
			var found []domainsystem.WebhookEndpoint
			for _, item := range items {
				if strings.HasPrefix(item.Name, prefix) {
					found = append(found, item)
				}
			}
			if !reflect.DeepEqual(found, test.want) {
				t.Fatalf("webhook endpoints = %+v, want %+v", found, test.want)
			}
		})
	}
	for _, want := range []domainsystem.WebhookEndpoint{mixed, old, empty} {
		got, err := repo.getWebhookEndpoint(ctx, want.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("get webhook endpoint %d = %+v, %v, want %+v", want.ID, got, err, want)
		}
	}
}
