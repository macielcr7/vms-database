package slack

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type observerSpy struct {
	mu     sync.Mutex
	status []string
}

func (o *observerSpy) ObserveAlertSlack(status string, _ time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.status = append(o.status, status)
}

func TestNotifier_DeliversSlackPayload(t *testing.T) {
	var (
		mu      sync.Mutex
		payload map[string]any
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		mu.Lock()
		defer mu.Unlock()
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode err=%v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	notifier, err := New(Config{
		Enabled:        true,
		WebhookURL:     server.URL,
		Channel:        "#alerts",
		Timeout:        time.Second,
		QueueSize:      1,
		DigestWindow:   time.Millisecond,
		DigestMaxItems: 10,
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        7,
		AlertType: "CONVERSION_FAILED",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "Conversion failed",
		Message:   "retry exhausted",
		Source:    "vms-convert",
	})

	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if payload["channel"] != "#alerts" {
		t.Fatalf("channel=%v", payload["channel"])
	}
	if payload["text"] == "" {
		t.Fatalf("missing text payload")
	}
}

func TestNotifier_DeliversResolvedLifecyclePayloadWhenEnabled(t *testing.T) {
	var (
		mu      sync.Mutex
		payload map[string]any
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		mu.Lock()
		defer mu.Unlock()
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode err=%v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	notifier, err := New(Config{
		Enabled:        true,
		WebhookURL:     server.URL,
		Channel:        "#alerts",
		Timeout:        time.Second,
		QueueSize:      1,
		DigestWindow:   time.Hour,
		DigestMaxItems: 10,
		NotifyResolved: true,
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	resolvedAt := time.Date(2026, time.March, 10, 16, 0, 0, 0, time.UTC)
	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{
		ID:         8,
		AlertType:  "DVR_OFFLINE",
		Severity:   domainsystem.AlertSeverityHigh,
		Title:      "DVR offline",
		Message:    "link recovered",
		Source:     "vms-engine",
		Resolved:   true,
		ResolvedAt: &resolvedAt,
	})

	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if payload["text"] == "" {
		t.Fatalf("missing text payload")
	}
	if payload["channel"] != "#alerts" {
		t.Fatalf("channel=%v", payload["channel"])
	}
}

func TestNotifier_DropsWhenQueueFull(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	observer := &observerSpy{}
	notifier, err := New(Config{
		Enabled:        true,
		WebhookURL:     server.URL,
		Timeout:        time.Second,
		QueueSize:      1,
		DigestWindow:   time.Hour,
		DigestMaxItems: 10,
	}, observer)
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	first := domainsystem.Alert{ID: 1, AlertType: "A", Severity: domainsystem.AlertSeverityHigh, Title: "A", Message: "A", Source: "svc"}
	second := domainsystem.Alert{ID: 2, AlertType: "B", Severity: domainsystem.AlertSeverityHigh, Title: "B", Message: "B", Source: "svc"}
	third := domainsystem.Alert{ID: 3, AlertType: "C", Severity: domainsystem.AlertSeverityHigh, Title: "C", Message: "C", Source: "svc"}
	notifier.NotifyAlertOpened(context.Background(), first)
	notifier.NotifyAlertOpened(context.Background(), second)
	notifier.NotifyAlertOpened(context.Background(), third)

	close(block)
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	foundDropped := false
	for _, status := range observer.status {
		if status == "dropped" {
			foundDropped = true
			break
		}
	}
	if !foundDropped {
		t.Fatalf("expected dropped metric, got %v", observer.status)
	}
}
