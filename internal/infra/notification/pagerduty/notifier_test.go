package pagerduty

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type observerSpy struct {
	mu      sync.Mutex
	actions []string
	status  []string
}

func (o *observerSpy) ObserveAlertPagerDuty(action string, status string, _ time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.actions = append(o.actions, action)
	o.status = append(o.status, status)
}

type stateRepoSpy struct {
	mu    sync.Mutex
	state domainsystem.AlertNotificationState
	found bool
	err   error
}

func (s *stateRepoSpy) FindNotificationState(_ context.Context, _ uint64, _ string) (domainsystem.AlertNotificationState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.found, s.err
}

func (s *stateRepoSpy) UpsertNotificationState(_ context.Context, p domainsystem.AlertNotificationStateUpsertParams) (domainsystem.AlertNotificationState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	notificationCount := uint64(1)
	if s.state.NotificationCount > 0 {
		notificationCount = s.state.NotificationCount + 1
	}
	remoteResourceID := s.state.RemoteResourceID
	remoteResourceURL := s.state.RemoteResourceURL
	s.state = domainsystem.AlertNotificationState{
		AlertID:              p.AlertID,
		Channel:              p.Channel,
		LastNotifiedSeverity: p.Severity,
		LastNotifiedAt:       p.NotifiedAt,
		NotificationCount:    notificationCount,
		RemoteResourceID:     remoteResourceID,
		RemoteResourceURL:    remoteResourceURL,
	}
	s.found = true
	return s.state, nil
}

func (s *stateRepoSpy) SetNotificationStateRemoteResource(_ context.Context, p domainsystem.AlertNotificationStateRemoteResourceParams) (domainsystem.AlertNotificationState, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return domainsystem.AlertNotificationState{}, false, s.err
	}
	if !s.found {
		return domainsystem.AlertNotificationState{}, false, nil
	}
	s.state.AlertID = p.AlertID
	s.state.Channel = p.Channel
	s.state.RemoteResourceID = ptrString(p.RemoteResourceID)
	if strings.TrimSpace(p.RemoteResourceURL) != "" {
		s.state.RemoteResourceURL = ptrString(p.RemoteResourceURL)
	}
	return s.state, true, nil
}

func TestNotifier_DeliversTriggerPayload(t *testing.T) {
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
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	notifier, err := New(Config{
		Enabled:      true,
		EventsAPIURL: server.URL,
		RoutingKey:   "pd-routing-key",
		Timeout:      time.Second,
		QueueSize:    1,
		AlertURLBase: "https://ops.example.com/system/alerts",
		RunbookURL:   "https://ops.example.com/runbooks/vms",
		StateStore:   &stateRepoSpy{},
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
		CreatedAt: time.Unix(100, 0),
		UpdatedAt: time.Unix(101, 0),
	})

	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if payload["event_action"] != "trigger" {
		t.Fatalf("event_action=%v", payload["event_action"])
	}
	if payload["dedup_key"] != "system-alert:7" {
		t.Fatalf("dedup_key=%v", payload["dedup_key"])
	}
	if payload["routing_key"] != "pd-routing-key" {
		t.Fatalf("routing_key=%v", payload["routing_key"])
	}
	if payload["client_url"] != "https://ops.example.com/system/alerts/7" {
		t.Fatalf("client_url=%v", payload["client_url"])
	}
	links, ok := payload["links"].([]any)
	if !ok || len(links) != 2 {
		t.Fatalf("links=%v", payload["links"])
	}
}

func TestEscalationKeepsPagerDutyIncidentAndBypassesMediumCooldown(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var event payload
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			t.Error(err)
		}
		if event.DedupKey != "system-alert:7" || event.EventAction != "trigger" || event.Payload == nil ||
			event.Payload.Severity != "error" || !strings.Contains(event.Payload.Summary, "Aumento de gravidade do alerta #7") {
			t.Errorf("unexpected escalation: %+v", event)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	store := &stateRepoSpy{found: true, state: domainsystem.AlertNotificationState{
		AlertID: 7, Channel: "pagerduty", NotificationCount: 1,
		LastNotifiedSeverity: domainsystem.AlertSeverityMedium, LastNotifiedAt: time.Now(),
	}}
	n, err := New(Config{
		Enabled: true, EventsAPIURL: server.URL, RoutingKey: "incoming", StateStore: store, ReNotifyWindow: time.Hour,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.NotifyAlertEscalated(t.Context(), domainsystem.Alert{ID: 7, AlertType: domainsystem.VideoDegraded, Severity: domainsystem.AlertSeverityHigh})
	if err := n.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 1 || store.state.NotificationCount != 2 || store.state.LastNotifiedSeverity != domainsystem.AlertSeverityHigh {
		t.Fatalf("requests=%d state=%+v", requests.Load(), store.state)
	}
}

func TestNotifier_DeliversResolveOnlyWhenPreviouslyDelivered(t *testing.T) {
	var (
		mu      sync.Mutex
		actions []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode err=%v", err)
		}
		mu.Lock()
		actions = append(actions, payload["event_action"].(string))
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	notifier, err := New(Config{
		Enabled:      true,
		EventsAPIURL: server.URL,
		RoutingKey:   "pd-routing-key",
		Timeout:      time.Second,
		QueueSize:    2,
		StateStore:   &stateRepoSpy{found: true},
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 9, AlertType: "DVR_OFFLINE"})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(actions) != 1 || actions[0] != "resolve" {
		t.Fatalf("actions=%v", actions)
	}
}

func TestNotifier_SkipsResolveWhenNeverDelivered(t *testing.T) {
	observer := &observerSpy{}
	notifier, err := New(Config{
		Enabled:    true,
		RoutingKey: "pd-routing-key",
		StateStore: &stateRepoSpy{found: false},
	}, observer)
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 10, AlertType: "DVR_OFFLINE"})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	if len(observer.actions) != 1 || observer.actions[0] != "resolve" || observer.status[0] != "skipped" {
		t.Fatalf("actions=%v status=%v", observer.actions, observer.status)
	}
}

func TestNotifier_DeliversAcknowledgeOnlyWhenPreviouslyDelivered(t *testing.T) {
	var (
		mu      sync.Mutex
		actions []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode err=%v", err)
		}
		mu.Lock()
		actions = append(actions, payload["event_action"].(string))
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	notifier, err := New(Config{
		Enabled:      true,
		EventsAPIURL: server.URL,
		RoutingKey:   "pd-routing-key",
		Timeout:      time.Second,
		QueueSize:    2,
		StateStore:   &stateRepoSpy{found: true},
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	notifier.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{ID: 11, AlertType: "DVR_OFFLINE"})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(actions) != 1 || actions[0] != "acknowledge" {
		t.Fatalf("actions=%v", actions)
	}
}

func TestNotifier_SkipsAcknowledgeWhenNeverDelivered(t *testing.T) {
	observer := &observerSpy{}
	notifier, err := New(Config{
		Enabled:    true,
		RoutingKey: "pd-routing-key",
		StateStore: &stateRepoSpy{found: false},
	}, observer)
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	notifier.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{ID: 12, AlertType: "DVR_OFFLINE"})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	if len(observer.actions) != 1 || observer.actions[0] != "acknowledge" || observer.status[0] != "skipped" {
		t.Fatalf("actions=%v status=%v", observer.actions, observer.status)
	}
}

func TestWebhookHandler_CorrelatesIncidentRemoteReference(t *testing.T) {
	stateRepo := &stateRepoSpy{
		found: true,
		state: domainsystem.AlertNotificationState{
			AlertID:              55,
			Channel:              "pagerduty",
			LastNotifiedSeverity: domainsystem.AlertSeverityCritical,
			LastNotifiedAt:       time.Now().UTC(),
			NotificationCount:    1,
		},
	}
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/incidents/PINC1/alerts" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"alerts":[{"alert_key":"system-alert:55","incident":{"id":"PINC1","html_url":"https://pagerduty.example/incidents/PINC1"}}]}`))
	}))
	defer apiServer.Close()

	notifier, err := New(Config{
		Enabled:        true,
		EventsAPIURL:   apiServer.URL + "/events",
		APIURL:         apiServer.URL,
		APIToken:       "token",
		WebhookEnabled: true,
		WebhookSecret:  "secret",
		RoutingKey:     "routing-key",
		Timeout:        time.Second,
		QueueSize:      1,
		StateStore:     stateRepo,
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	req := httptest.NewRequest(http.MethodPost, DefaultWebhookPath, strings.NewReader(`{"event":{"event_type":"incident.triggered","data":{"id":"PINC1","html_url":"https://pagerduty.example/incidents/PINC1"}}}`))
	req.Header.Set(webhookSecretHeaderName, "secret")
	rec := httptest.NewRecorder()

	notifier.WebhookHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d want %d", rec.Code, http.StatusAccepted)
	}
	state, found, err := stateRepo.FindNotificationState(context.Background(), 55, "pagerduty")
	if err != nil || !found {
		t.Fatalf("FindNotificationState() found=%v err=%v", found, err)
	}
	if state.RemoteResourceID == nil || *state.RemoteResourceID != "PINC1" {
		t.Fatalf("RemoteResourceID=%v", state.RemoteResourceID)
	}
	if state.RemoteResourceURL == nil || *state.RemoteResourceURL != "https://pagerduty.example/incidents/PINC1" {
		t.Fatalf("RemoteResourceURL=%v", state.RemoteResourceURL)
	}
}

func TestNotifier_AcknowledgeCreatesIncidentNoteWhenCorrelated(t *testing.T) {
	var (
		mu          sync.Mutex
		actions     []string
		noteBodies  []string
		fromHeaders []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		switch r.URL.Path {
		case "/events":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode err=%v", err)
			}
			mu.Lock()
			actions = append(actions, payload["event_action"].(string))
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
		case "/incidents/PINC2/notes":
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			noteBodies = append(noteBodies, string(body))
			fromHeaders = append(fromHeaders, r.Header.Get("From"))
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	stateRepo := &stateRepoSpy{
		found: true,
		state: domainsystem.AlertNotificationState{
			AlertID:              12,
			Channel:              "pagerduty",
			LastNotifiedSeverity: domainsystem.AlertSeverityCritical,
			LastNotifiedAt:       time.Now().UTC(),
			NotificationCount:    1,
			RemoteResourceID:     ptrString("PINC2"),
		},
	}
	notifier, err := New(Config{
		Enabled:      true,
		EventsAPIURL: server.URL + "/events",
		APIURL:       server.URL,
		APIToken:     "token",
		FromEmail:    "ops@example.com",
		RoutingKey:   "pd-routing-key",
		Timeout:      time.Second,
		QueueSize:    2,
		StateStore:   stateRepo,
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	now := time.Date(2026, time.March, 10, 19, 0, 0, 0, time.UTC)
	notifier.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{
		ID:             12,
		AlertType:      "DVR_OFFLINE",
		Severity:       domainsystem.AlertSeverityCritical,
		Title:          "DVR offline",
		Acknowledged:   true,
		AcknowledgedBy: ptrUint64(99),
		AcknowledgedAt: &now,
		UpdatedAt:      now,
	})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(actions) != 1 || actions[0] != "acknowledge" {
		t.Fatalf("actions=%v", actions)
	}
	if len(noteBodies) != 1 {
		t.Fatalf("noteBodies=%v", noteBodies)
	}
	if len(fromHeaders) != 1 || fromHeaders[0] != "ops@example.com" {
		t.Fatalf("fromHeaders=%v", fromHeaders)
	}
	if !strings.Contains(noteBodies[0], "acknowledged by user #99") {
		t.Fatalf("noteBodies=%v", noteBodies)
	}
}

func TestNotifier_RepeatTriggerCreatesIncidentNoteWhenCorrelated(t *testing.T) {
	var (
		mu         sync.Mutex
		actions    []string
		noteBodies []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		switch r.URL.Path {
		case "/events":
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode err=%v", err)
			}
			mu.Lock()
			actions = append(actions, payload["event_action"].(string))
			mu.Unlock()
			w.WriteHeader(http.StatusAccepted)
		case "/incidents/PINC3/notes":
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			noteBodies = append(noteBodies, string(body))
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	stateRepo := &stateRepoSpy{
		found: true,
		state: domainsystem.AlertNotificationState{
			AlertID:              21,
			Channel:              "pagerduty",
			LastNotifiedSeverity: domainsystem.AlertSeverityHigh,
			LastNotifiedAt:       time.Now().UTC().Add(-time.Hour),
			NotificationCount:    1,
			RemoteResourceID:     ptrString("PINC3"),
		},
	}
	notifier, err := New(Config{
		Enabled:        true,
		EventsAPIURL:   server.URL + "/events",
		APIURL:         server.URL,
		APIToken:       "token",
		FromEmail:      "ops@example.com",
		RoutingKey:     "pd-routing-key",
		Timeout:        time.Second,
		QueueSize:      2,
		ReNotifyWindow: 0,
		StateStore:     stateRepo,
	}, &observerSpy{})
	if err != nil {
		t.Fatalf("New() err=%v", err)
	}

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        21,
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "DVR offline",
		Message:   "still offline",
		UpdatedAt: time.Date(2026, time.March, 10, 20, 0, 0, 0, time.UTC),
	})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(actions) != 1 || actions[0] != "trigger" {
		t.Fatalf("actions=%v", actions)
	}
	if len(noteBodies) != 1 {
		t.Fatalf("noteBodies=%v", noteBodies)
	}
	if !strings.Contains(noteBodies[0], "VMS alert re-notified.") {
		t.Fatalf("noteBodies=%v", noteBodies)
	}
	if !strings.Contains(noteBodies[0], "\"content\":\"VMS alert re-notified.") {
		t.Fatalf("noteBodies=%v", noteBodies)
	}
}

func ptrString(value string) *string {
	return &value
}

func ptrUint64(value uint64) *uint64 {
	return &value
}

func TestNotifier_ShutdownCancelsIncidentNoteAndDiscardsQueuedEvents(t *testing.T) {
	noteStarted := make(chan struct{})
	noteCanceled := make(chan struct{})
	release := make(chan struct{})
	var eventRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.URL.Path != "/incidents/P123/notes" {
			eventRequests.Add(1)
			w.WriteHeader(http.StatusAccepted)
			return
		}
		close(noteStarted)
		select {
		case <-r.Context().Done():
			close(noteCanceled)
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)

	observer := &observerSpy{}
	notifier, err := New(Config{
		Enabled: true, RoutingKey: "test-key", EventsAPIURL: server.URL + "/events",
		APIURL: server.URL, APIToken: "test-token", FromEmail: "ops@example.test",
		StateStore: &stateRepoSpy{
			found: true,
			state: domainsystem.AlertNotificationState{RemoteResourceID: ptrString("P123")},
		},
		Timeout: time.Minute, QueueSize: 1,
	}, observer)
	if err != nil {
		t.Fatal(err)
	}
	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 1})
	select {
	case <-noteStarted:
	case <-time.After(time.Second):
		t.Fatal("incident note did not start")
	}
	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{ID: 2})
	notifier.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{ID: 3})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := notifier.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown() error = %v, want deadline exceeded", err)
	}
	select {
	case <-noteCanceled:
	case <-time.After(time.Second):
		t.Fatal("incident note request was not canceled")
	}
	waitCtx, waitCancel := context.WithTimeout(context.Background(), time.Second)
	defer waitCancel()
	if err := notifier.Shutdown(waitCtx); err != nil {
		t.Fatalf("waiting for shutdown: %v", err)
	}
	if got := eventRequests.Load(); got != 0 {
		t.Fatalf("events API requests = %d, want 0", got)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	if got := slices.Index(observer.actions, "resolve_note"); got < 0 || observer.status[got] != "failed" {
		t.Errorf("missing failed resolve note, got %v / %v", observer.actions, observer.status)
	}
	var dropped int
	for _, status := range observer.status {
		if status == "dropped" {
			dropped++
		}
	}
	if dropped != 2 {
		t.Errorf("dropped = %d, want 2", dropped)
	}
}
