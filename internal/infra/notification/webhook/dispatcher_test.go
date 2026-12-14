package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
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
	now        time.Time
	completed  chan domainsystem.WebhookDelivery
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

func (s *webhookRepoSpy) RecordWebhookDelivery(ctx context.Context, p portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	return s.record(p), nil
}

func (s *webhookRepoSpy) record(p portssystem.RecordWebhookDeliveryParams) domainsystem.WebhookDelivery {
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
	return item
}

func (s *webhookRepoSpy) databaseNow() time.Time {
	if s.now.IsZero() {
		return time.Now().UTC()
	}
	return s.now
}

func (s *webhookRepoSpy) ClaimDueWebhookDelivery(ctx context.Context, lease time.Duration) (domainsystem.WebhookDelivery, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domainsystem.WebhookDelivery{}, false, err
	}

	now := s.databaseNow()
	for idx := range s.deliveries {
		item := s.deliveries[idx]
		if item.Status != domainsystem.WebhookDeliveryStatusFailed || item.NextAttemptAt == nil || item.NextAttemptAt.After(now) {
			continue
		}
		reclaimed := item.RetryClaimedAt != nil
		if reclaimed && item.RetryClaimedAt.After(now.Add(-lease)) {
			continue
		}

		claimedAt := now.Truncate(time.Second)
		s.deliveries[idx].RetryClaimedAt = &claimedAt
		item.RetryClaimedAt = &claimedAt
		return item, reclaimed, nil
	}
	return domainsystem.WebhookDelivery{}, false, nil
}

func (s *webhookRepoSpy) FinalizeWebhookDeliveryRetry(ctx context.Context, deliveryID uint64, claimedAt time.Time, lease time.Duration, outcome *portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domainsystem.WebhookDelivery{}, err
	}

	for idx := range s.deliveries {
		item := &s.deliveries[idx]
		if item.ID != deliveryID || item.NextAttemptAt == nil || item.RetryClaimedAt == nil || !item.RetryClaimedAt.Equal(claimedAt) || !claimedAt.After(s.databaseNow().Add(-lease)) {
			continue
		}
		item.NextAttemptAt = nil
		item.RetryClaimedAt = nil
		if outcome != nil {
			params := *outcome
			params.RetryOfDeliveryID = &deliveryID
			delivery := s.record(params)
			if s.completed != nil {
				s.completed <- delivery
			}
			return delivery, nil
		}
		return domainsystem.WebhookDelivery{}, nil
	}
	return domainsystem.WebhookDelivery{}, portscommon.ErrConflict
}

func TestDispatcher_EscalationPreservesIdentityAndSeverityFilter(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var got payload
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		if got.Event != "system_alert.escalated" || r.Header.Get("X-VMS-Event") != got.Event ||
			got.Alert.ID != 42 || !got.Alert.Acknowledged || got.Alert.Resolved || got.Alert.Severity != domainsystem.AlertSeverityHigh ||
			got.Alert.AlertType != domainsystem.VideoDegraded || got.Alert.Title != "Camera video degraded" {
			t.Errorf("unexpected escalation payload: %+v", got)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	repo := &webhookRepoSpy{targets: []domainsystem.WebhookDispatchTarget{
		{EndpointID: 1, Scope: domainsystem.WebhookDeliveryScopeManaged, URL: server.URL, MinSeverity: domainsystem.AlertSeverityCritical},
		{EndpointID: 2, Scope: domainsystem.WebhookDeliveryScopeManaged, URL: server.URL, MinSeverity: domainsystem.AlertSeverityHigh},
	}}
	d, err := New(Config{Enabled: true, URL: server.URL, AlertWebhookMinSeverity: domainsystem.AlertSeverityCritical}, repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	alert := domainsystem.Alert{ID: 42, AlertType: domainsystem.VideoDegraded, Title: "Camera video degraded", Severity: domainsystem.AlertSeverityHigh, Acknowledged: true}
	d.NotifyAlertEscalated(t.Context(), alert)
	if err := d.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 || len(repo.deliveries) != 1 || repo.deliveries[0].WebhookEvent != "system_alert.escalated" ||
		repo.deliveries[0].EndpointID == nil || *repo.deliveries[0].EndpointID != 2 || repo.deliveries[0].AlertID != alert.ID {
		t.Fatalf("unexpected deliveries: %+v", repo.deliveries)
	}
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

func TestDispatcher_ShutdownCancelsInFlightAndDropsQueued(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if requests.Add(1) != 1 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		close(started)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)

	observer := &observerSpy{}
	dispatcher, err := New(Config{Enabled: true, URL: server.URL, Timeout: time.Minute, QueueSize: 1}, nil, observer)
	if err != nil {
		t.Fatal(err)
	}
	dispatcher.NotifyAlertOpened(context.Background(), domainsystem.Alert{ID: 1})
	waitSignal(t, started, "first request")
	dispatcher.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 2})
	dispatcher.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{ID: 3})
	forceShutdown(t, dispatcher)
	waitSignal(t, canceled, "HTTP cancellation")
	waitForShutdown(t, dispatcher)

	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	for _, status := range []string{"opened:failed", "resolved:enqueued", "resolved:dropped", "acknowledged:dropped"} {
		if !slices.Contains(observer.status, status) {
			t.Errorf("missing %s in %v", status, observer.status)
		}
	}
}

func TestDispatcher_RetryClaimsOneAtATimeAndResumesAfterShutdown(t *testing.T) {
	firstStarted := make(chan struct{})
	firstCanceled := make(chan struct{})
	resumed := make(chan struct{}, 1)
	release := make(chan struct{})
	var firstRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		switch r.URL.Path {
		case "/slow":
			if firstRequests.Add(1) == 1 {
				close(firstStarted)
				select {
				case <-r.Context().Done():
					close(firstCanceled)
				case <-release:
				}
				return
			}
			resumed <- struct{}{}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	defer close(release)

	now := time.Now().UTC().Truncate(time.Second)
	due := now.Add(-time.Second)
	payload := "{}"
	repo := &webhookRepoSpy{
		now:       now,
		completed: make(chan domainsystem.WebhookDelivery, 2),
		targets: []domainsystem.WebhookDispatchTarget{
			{EndpointID: 1, Name: "slow", URL: server.URL + "/slow", Scope: domainsystem.WebhookDeliveryScopeManaged, TimeoutSeconds: 30},
			{EndpointID: 2, Name: "fast", URL: server.URL + "/fast", Scope: domainsystem.WebhookDeliveryScopeManaged, TimeoutSeconds: 30},
		},
	}
	for _, target := range repo.targets {
		if _, err := repo.RecordWebhookDelivery(context.Background(), portssystem.RecordWebhookDeliveryParams{
			EndpointID: &target.EndpointID, AlertID: target.EndpointID,
			WebhookEvent: "system_alert.opened", Status: domainsystem.WebhookDeliveryStatusFailed,
			AttemptNumber: 1, MaxAttempts: 2, NextAttemptAt: &due, PayloadJSON: &payload,
		}); err != nil {
			t.Fatal(err)
		}
	}

	first, err := New(Config{RetryPollInterval: time.Millisecond}, repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer waitForShutdown(t, first)
	waitSignal(t, firstStarted, "first retry")
	observer := &observerSpy{}
	second, err := New(Config{RetryPollInterval: time.Millisecond}, repo, observer)
	if err != nil {
		t.Fatal(err)
	}
	defer waitForShutdown(t, second)
	select {
	case delivery := <-repo.completed:
		if delivery.RetryOfDeliveryID == nil || *delivery.RetryOfDeliveryID != 2 {
			t.Fatalf("independent retry recorded unexpected delivery: %+v", delivery)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("independent retry did not complete")
	}

	forceShutdown(t, first)
	waitSignal(t, firstCanceled, "retry cancellation")
	waitForShutdown(t, first)
	repo.mu.Lock()
	remaining := repo.deliveries[0]
	repo.now = now.Add(retryLease + time.Second)
	repo.mu.Unlock()
	if remaining.NextAttemptAt == nil || remaining.RetryClaimedAt == nil {
		t.Fatalf("canceled retry lost its durable state: %+v", remaining)
	}

	waitSignal(t, resumed, "resumed retry")
	waitForShutdown(t, second)
	if got := firstRequests.Load(); got != 2 {
		t.Fatalf("slow requests = %d, want 2", got)
	}
	repo.mu.Lock()
	defer repo.mu.Unlock()
	if len(repo.deliveries) != 4 || repo.deliveries[0].NextAttemptAt != nil || repo.deliveries[1].NextAttemptAt != nil {
		t.Fatalf("retry chain = %+v", repo.deliveries)
	}
	for idx, delivery := range repo.deliveries[2:] {
		if delivery.Status != domainsystem.WebhookDeliveryStatusSuccess || delivery.RetryOfDeliveryID == nil || *delivery.RetryOfDeliveryID != uint64(2-idx) {
			t.Fatalf("unexpected retry result: %+v", delivery)
		}
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	if !slices.Contains(observer.status, "retry:resumed") {
		t.Errorf("missing resumed metric in %v", observer.status)
	}
}

func forceShutdown(t *testing.T, dispatcher *Dispatcher) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := dispatcher.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown() error = %v, want deadline exceeded", err)
	}
}

func waitForShutdown(t *testing.T, dispatcher *Dispatcher) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := dispatcher.Shutdown(ctx); err != nil {
		t.Fatalf("waiting for shutdown: %v", err)
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}, activity string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(3 * time.Second):
		t.Fatalf("timeout waiting for %s", activity)
	}
}
