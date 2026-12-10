package webhook

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type observerSpy struct {
	mu     sync.Mutex
	status []string
}

func (o *observerSpy) ObserveAlertWebhook(action string, status string, _ time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.status = append(o.status, action+":"+status)
}

type webhookRepoSpy struct {
	mu         sync.Mutex
	targets    []domainsystem.WebhookDispatchTarget
	deliveries []domainsystem.WebhookDelivery
}

func (s *webhookRepoSpy) ListActiveWebhookDispatchTargets(context.Context) ([]domainsystem.WebhookDispatchTarget, error) {
	return s.targets, nil
}

func (s *webhookRepoSpy) GetWebhookDispatchTarget(_ context.Context, endpointID uint64) (domainsystem.WebhookDispatchTarget, error) {
	for _, item := range s.targets {
		if item.EndpointID == endpointID {
			return item, nil
		}
	}
	return domainsystem.WebhookDispatchTarget{}, nil
}

func (s *webhookRepoSpy) RecordWebhookDelivery(_ context.Context, p portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := uint64(len(s.deliveries) + 1)
	item := domainsystem.WebhookDelivery{
		ID:                  id,
		EndpointID:          p.EndpointID,
		EndpointName:        p.EndpointName,
		EndpointURL:         p.EndpointURL,
		EndpointScope:       p.EndpointScope,
		AlertID:             p.AlertID,
		WebhookEvent:        p.WebhookEvent,
		Status:              p.Status,
		HTTPStatus:          p.HTTPStatus,
		DurationMs:          p.DurationMs,
		ErrorMessage:        p.ErrorMessage,
		RetryOfDeliveryID:   p.RetryOfDeliveryID,
		AttemptNumber:       p.AttemptNumber,
		MaxAttempts:         p.MaxAttempts,
		RetryBackoffSeconds: p.RetryBackoffSeconds,
		NextAttemptAt:       p.NextAttemptAt,
		PayloadJSON:         p.PayloadJSON,
		AttemptedAt:         p.AttemptedAt,
		CreatedAt:           p.AttemptedAt,
	}
	s.deliveries = append(s.deliveries, item)
	return item, nil
}

func (s *webhookRepoSpy) ClaimDueWebhookDeliveries(_ context.Context, now time.Time, limit uint32, staleAfter time.Duration) ([]domainsystem.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if limit == 0 {
		limit = 20
	}
	if staleAfter <= 0 {
		staleAfter = time.Minute
	}

	items := make([]domainsystem.WebhookDelivery, 0)
	for idx := range s.deliveries {
		item := s.deliveries[idx]
		if item.Status != domainsystem.WebhookDeliveryStatusFailed || item.NextAttemptAt == nil {
			continue
		}
		if item.NextAttemptAt.After(now) {
			continue
		}
		if item.RetryClaimedAt != nil && item.RetryClaimedAt.After(now.Add(-staleAfter)) {
			continue
		}

		claimedAt := now.UTC()
		s.deliveries[idx].RetryClaimedAt = &claimedAt
		item.RetryClaimedAt = &claimedAt
		items = append(items, item)
		if uint32(len(items)) >= limit {
			break
		}
	}
	return items, nil
}

func (s *webhookRepoSpy) FinalizeWebhookDeliveryRetry(_ context.Context, deliveryID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for idx := range s.deliveries {
		if s.deliveries[idx].ID != deliveryID {
			continue
		}
		s.deliveries[idx].NextAttemptAt = nil
		s.deliveries[idx].RetryClaimedAt = nil
		return nil
	}
	return nil
}

func TestDispatcher_DeliversAlert(t *testing.T) {
	var (
		mu           sync.Mutex
		payload      map[string]any
		gotTimestamp string
		gotSignature string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		mu.Lock()
		defer mu.Unlock()
		if r.Method != http.MethodPost {
			t.Fatalf("method=%s", r.Method)
		}
		if got := r.Header.Get("X-VMS-Event"); got != "system_alert.opened" {
			t.Fatalf("X-VMS-Event=%q", got)
		}
		gotTimestamp = r.Header.Get("X-VMS-Timestamp")
		gotSignature = r.Header.Get("X-VMS-Signature")
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode err=%v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	observer := &observerSpy{}
	dispatcher, err := New(Config{
		Enabled:   true,
		URL:       server.URL,
		Secret:    "super-secret",
		Timeout:   time.Second,
		QueueSize: 1,
	}, nil, observer)
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	dispatcher.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        10,
		AlertType: "CONVERSION_FAILED",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "Conversion failed",
		Message:   "retry exhausted",
		Source:    "vms-convert",
		CreatedAt: time.Date(2026, time.March, 9, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, time.March, 9, 10, 0, 0, 0, time.UTC),
	})

	if err := dispatcher.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if payload["event"] != "system_alert.opened" {
		t.Fatalf("event=%v", payload["event"])
	}
	alert, ok := payload["alert"].(map[string]any)
	if !ok {
		t.Fatalf("missing alert payload")
	}
	if alert["alert_type"] != "CONVERSION_FAILED" {
		t.Fatalf("alert_type=%v", alert["alert_type"])
	}
	if gotTimestamp == "" {
		t.Fatalf("missing timestamp header")
	}
	if gotSignature == "" {
		t.Fatalf("missing signature header")
	}
}

func TestBuildSignature_UsesTimestampAndBody(t *testing.T) {
	got := buildSignature("secret", "2026-03-31T12:00:00Z", []byte(`{"x":1}`))
	if got != "sha256=4da6ac07e18c7792d3385c2a85b888827a3c18ee3403d79ae63f615d468acd83" {
		t.Fatalf("signature=%q", got)
	}
}

func TestDispatcher_DeliversResolvedLifecycleEvent(t *testing.T) {
	var (
		mu          sync.Mutex
		gotEvent    string
		payloadBody map[string]any
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		mu.Lock()
		defer mu.Unlock()
		gotEvent = r.Header.Get("X-VMS-Event")
		if err := json.NewDecoder(r.Body).Decode(&payloadBody); err != nil {
			t.Fatalf("decode err=%v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	dispatcher, err := New(Config{Enabled: true, URL: server.URL, Timeout: time.Second, QueueSize: 1}, nil, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	resolvedAt := time.Date(2026, time.March, 10, 15, 0, 0, 0, time.UTC)
	dispatcher.NotifyAlertResolved(context.Background(), domainsystem.Alert{
		ID:         22,
		AlertType:  "DVR_OFFLINE",
		Severity:   domainsystem.AlertSeverityHigh,
		Title:      "DVR offline",
		Message:    "device reachable again",
		Source:     "vms-engine",
		Resolved:   true,
		ResolvedAt: &resolvedAt,
		CreatedAt:  time.Date(2026, time.March, 10, 14, 0, 0, 0, time.UTC),
		UpdatedAt:  resolvedAt,
	})

	if err := dispatcher.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if gotEvent != "system_alert.resolved" {
		t.Fatalf("X-VMS-Event=%q", gotEvent)
	}
	if payloadBody["event"] != "system_alert.resolved" {
		t.Fatalf("event=%v", payloadBody["event"])
	}
}

func TestDispatcher_DropsWhenQueueFull(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-block
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	observer := &observerSpy{}
	dispatcher, err := New(Config{
		Enabled:   true,
		URL:       server.URL,
		Timeout:   time.Second,
		QueueSize: 1,
	}, nil, observer)
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	first := domainsystem.Alert{ID: 1, AlertType: "A", Severity: domainsystem.AlertSeverityHigh, Title: "A", Message: "A", Source: "svc"}
	second := domainsystem.Alert{ID: 2, AlertType: "B", Severity: domainsystem.AlertSeverityHigh, Title: "B", Message: "B", Source: "svc"}
	third := domainsystem.Alert{ID: 3, AlertType: "C", Severity: domainsystem.AlertSeverityHigh, Title: "C", Message: "C", Source: "svc"}

	dispatcher.NotifyAlertOpened(context.Background(), first)
	dispatcher.NotifyAlertOpened(context.Background(), second)
	dispatcher.NotifyAlertOpened(context.Background(), third)

	close(block)
	if err := dispatcher.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	foundDropped := false
	for _, status := range observer.status {
		if status == "opened:dropped" {
			foundDropped = true
			break
		}
	}
	if !foundDropped {
		t.Fatalf("expected dropped metric, got %v", observer.status)
	}
}

func TestDispatcher_RetriesManagedEndpointDelivery(t *testing.T) {
	var (
		mu       sync.Mutex
		attempts int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	repo := &webhookRepoSpy{
		targets: []domainsystem.WebhookDispatchTarget{
			{
				EndpointID:          7,
				Name:                "NOC",
				URL:                 server.URL,
				Scope:               domainsystem.WebhookDeliveryScopeManaged,
				MinSeverity:         domainsystem.AlertSeverityLow,
				TimeoutSeconds:      1,
				RetryMaxAttempts:    1,
				RetryBackoffSeconds: 1,
			},
		},
	}

	dispatcher, err := New(Config{QueueSize: 1, RetryPollInterval: 25 * time.Millisecond}, repo, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	dispatcher.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        51,
		AlertType: "CAMERA_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "Camera offline",
		Message:   "camera unreachable",
		Source:    "vms-engine",
		CreatedAt: time.Date(2026, time.March, 31, 12, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, time.March, 31, 12, 0, 0, 0, time.UTC),
	})

	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		gotAttempts := attempts
		mu.Unlock()
		if gotAttempts >= 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err := dispatcher.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	gotAttempts := attempts
	mu.Unlock()
	if gotAttempts != 2 {
		t.Fatalf("attempts=%d, want 2", gotAttempts)
	}

	repo.mu.Lock()
	defer repo.mu.Unlock()
	if len(repo.deliveries) != 2 {
		t.Fatalf("deliveries=%d, want 2", len(repo.deliveries))
	}
	if repo.deliveries[0].Status != domainsystem.WebhookDeliveryStatusFailed || repo.deliveries[0].NextAttemptAt != nil {
		t.Fatalf("first delivery=%+v", repo.deliveries[0])
	}
	if repo.deliveries[1].Status != domainsystem.WebhookDeliveryStatusSuccess {
		t.Fatalf("second delivery=%+v", repo.deliveries[1])
	}
}
