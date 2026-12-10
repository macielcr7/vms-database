package pagerduty

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	alertsuppression "github.com/macielcr7/vms-database/internal/infra/notification/suppression"
	alerttemplate "github.com/macielcr7/vms-database/internal/infra/notification/template"
)

const (
	defaultEventsAPIURL     = "https://events.pagerduty.com/v2/enqueue"
	defaultAPIURL           = "https://api.pagerduty.com"
	DefaultWebhookPath      = "/internal/v1/alerting/pagerduty/webhook"
	webhookSecretHeaderName = "X-VMS-PagerDuty-Webhook-Secret"
)

type Config struct {
	Enabled        bool
	EventsAPIURL   string
	APIURL         string
	APIToken       string
	FromEmail      string
	WebhookEnabled bool
	WebhookSecret  string
	RoutingKey     string
	Timeout        time.Duration
	QueueSize      int
	ReNotifyWindow time.Duration
	AlertURLBase   string
	RunbookURL     string
	StateStore     portssystem.AlertNotificationStateRepository
}

type metricsObserver interface {
	ObserveAlertPagerDuty(action string, status string, dur time.Duration)
}

type Notifier struct {
	eventsAPIURL string
	routingKey   string
	alertURLBase string
	runbookURL   string
	fromEmail    string
	client       *http.Client
	apiClient    *apiClient
	queue        chan deliveryEvent
	controller   *alertsuppression.Controller
	stateStore   portssystem.AlertNotificationStateRepository
	metrics      metricsObserver
	webhook      *webhookHandler

	mu     sync.RWMutex
	closed bool
	wg     sync.WaitGroup
}

type apiClient struct {
	baseURL string
	token   string
	client  *http.Client
}

type deliveryEvent struct {
	action string
	alert  domainsystem.Alert
}

type payload struct {
	RoutingKey  string        `json:"routing_key"`
	EventAction string        `json:"event_action"`
	DedupKey    string        `json:"dedup_key"`
	Payload     *eventPayload `json:"payload,omitempty"`
	Client      string        `json:"client,omitempty"`
	ClientURL   string        `json:"client_url,omitempty"`
	Links       []eventLink   `json:"links,omitempty"`
}

type eventPayload struct {
	Summary       string         `json:"summary"`
	Source        string         `json:"source"`
	Severity      string         `json:"severity"`
	Component     string         `json:"component,omitempty"`
	Group         string         `json:"group,omitempty"`
	Class         string         `json:"class,omitempty"`
	CustomDetails map[string]any `json:"custom_details,omitempty"`
}

type eventLink struct {
	Href string `json:"href"`
	Text string `json:"text"`
}

type incidentAlertsResponse struct {
	Alerts []incidentAlert `json:"alerts"`
}

type incidentAlert struct {
	AlertKey string            `json:"alert_key"`
	Body     incidentAlertBody `json:"body"`
	Incident incidentRef       `json:"incident"`
}

type incidentAlertBody struct {
	Details map[string]any `json:"details"`
}

type incidentRef struct {
	ID      string `json:"id"`
	HTMLURL string `json:"html_url"`
}

type pagerDutyWebhookEnvelope struct {
	Event pagerDutyWebhookEvent `json:"event"`
}

type pagerDutyWebhookEvent struct {
	EventType string                    `json:"event_type"`
	Data      pagerDutyWebhookEventData `json:"data"`
}

type pagerDutyWebhookEventData struct {
	ID       string      `json:"id"`
	HTMLURL  string      `json:"html_url"`
	Incident incidentRef `json:"incident"`
}

type webhookHandler struct {
	secret    string
	correlate func(context.Context, string, string) error
	observe   func(string, string, time.Duration)
}

func New(cfg Config, observer metricsObserver) (*Notifier, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	routingKey := strings.TrimSpace(cfg.RoutingKey)
	if routingKey == "" {
		return nil, fmt.Errorf("ALERT_PAGERDUTY_ROUTING_KEY is required when ALERT_PAGERDUTY_ENABLED=true")
	}

	eventsAPIURL := strings.TrimSpace(cfg.EventsAPIURL)
	if eventsAPIURL == "" {
		eventsAPIURL = defaultEventsAPIURL
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = 100
	}

	httpClient := &http.Client{Timeout: timeout}
	api := newAPIClient(cfg.APIURL, cfg.APIToken, httpClient)

	notifier := &Notifier{
		eventsAPIURL: eventsAPIURL,
		routingKey:   routingKey,
		alertURLBase: strings.TrimRight(strings.TrimSpace(cfg.AlertURLBase), "/"),
		runbookURL:   strings.TrimSpace(cfg.RunbookURL),
		fromEmail:    strings.TrimSpace(cfg.FromEmail),
		client:       httpClient,
		apiClient:    api,
		queue:        make(chan deliveryEvent, queueSize),
		controller: alertsuppression.New(cfg.StateStore, alertsuppression.Config{
			Channel:        "pagerduty",
			ReNotifyWindow: cfg.ReNotifyWindow,
		}),
		stateStore: cfg.StateStore,
		metrics:    observer,
	}
	if cfg.WebhookEnabled && api != nil {
		notifier.webhook = &webhookHandler{
			secret: strings.TrimSpace(cfg.WebhookSecret),
			correlate: func(ctx context.Context, incidentID string, incidentURL string) error {
				return notifier.correlateIncident(ctx, incidentID, incidentURL)
			},
			observe: notifier.observe,
		}
	}

	notifier.wg.Add(1)
	go notifier.worker()
	return notifier, nil
}

func (n *Notifier) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	if n.controller != nil && !n.controller.ShouldNotify(context.Background(), alert) {
		n.observe("trigger", "suppressed", 0)
		return
	}
	if n.enqueue(deliveryEvent{action: "trigger", alert: alert}) {
		n.observe("trigger", "enqueued", 0)
		return
	}
	n.observe("trigger", "dropped", 0)
	slog.Warn(
		"pagerduty alert queue full; dropping trigger event",
		"event", "DATABASE_ALERT_PAGERDUTY_DROPPED",
		"alert_id", alert.ID,
		"alert_type", alert.AlertType,
	)
}

func (n *Notifier) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	shouldSend, err := n.shouldSendLifecycle(context.Background(), alert)
	if err != nil {
		slog.Warn(
			"pagerduty resolve state lookup failed; failing open",
			"event", "DATABASE_ALERT_PAGERDUTY_RESOLVE_LOOKUP_FAILED",
			"alert_id", alert.ID,
			"alert_type", alert.AlertType,
			"error", err,
		)
	}
	if !shouldSend {
		n.observe("resolve", "skipped", 0)
		return
	}
	if n.enqueue(deliveryEvent{action: "resolve", alert: alert}) {
		n.observe("resolve", "enqueued", 0)
		return
	}
	n.observe("resolve", "dropped", 0)
	slog.Warn(
		"pagerduty alert queue full; dropping resolve event",
		"event", "DATABASE_ALERT_PAGERDUTY_DROPPED",
		"alert_id", alert.ID,
		"alert_type", alert.AlertType,
	)
}

func (n *Notifier) NotifyAlertAcknowledged(_ context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	shouldSend, err := n.shouldSendLifecycle(context.Background(), alert)
	if err != nil {
		slog.Warn(
			"pagerduty acknowledge state lookup failed; failing open",
			"event", "DATABASE_ALERT_PAGERDUTY_ACKNOWLEDGE_LOOKUP_FAILED",
			"alert_id", alert.ID,
			"alert_type", alert.AlertType,
			"error", err,
		)
	}
	if !shouldSend {
		n.observe("acknowledge", "skipped", 0)
		return
	}
	if n.enqueue(deliveryEvent{action: "acknowledge", alert: alert}) {
		n.observe("acknowledge", "enqueued", 0)
		return
	}
	n.observe("acknowledge", "dropped", 0)
	slog.Warn(
		"pagerduty alert queue full; dropping acknowledge event",
		"event", "DATABASE_ALERT_PAGERDUTY_DROPPED",
		"alert_id", alert.ID,
		"alert_type", alert.AlertType,
	)
}

func (n *Notifier) WebhookHandler() http.Handler {
	if n == nil || n.webhook == nil {
		return nil
	}
	return n.webhook
}

func (n *Notifier) Shutdown(ctx context.Context) error {
	if n == nil {
		return nil
	}

	n.mu.Lock()
	if !n.closed {
		n.closed = true
		close(n.queue)
	}
	n.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		n.wg.Wait()
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *Notifier) enqueue(item deliveryEvent) bool {
	n.mu.RLock()
	if n.closed {
		n.mu.RUnlock()
		return false
	}
	ch := n.queue
	n.mu.RUnlock()

	select {
	case ch <- item:
		return true
	default:
		return false
	}
}

func (n *Notifier) worker() {
	defer n.wg.Done()
	for item := range n.queue {
		n.deliver(item)
	}
}

func (n *Notifier) shouldSendLifecycle(ctx context.Context, alert domainsystem.Alert) (bool, error) {
	if n.stateStore == nil {
		return true, nil
	}
	_, found, err := n.stateStore.FindNotificationState(ctx, alert.ID, "pagerduty")
	if err != nil {
		return true, err
	}
	return found, nil
}

func (n *Notifier) deliver(item deliveryEvent) {
	if item.action == "acknowledge" || item.action == "resolve" {
		n.maybeCreateLifecycleNote(item)
	}

	body, err := json.Marshal(buildPayload(item.action, n.routingKey, n.alertURLBase, n.runbookURL, item.alert))
	if err != nil {
		n.observe(item.action, "failed", 0)
		slog.Warn(
			"failed to marshal pagerduty alert payload",
			"event", "DATABASE_ALERT_PAGERDUTY_FAILED",
			"action", item.action,
			"alert_id", item.alert.ID,
			"error", err,
		)
		return
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, n.eventsAPIURL, bytes.NewReader(body))
	if err != nil {
		n.observe(item.action, "failed", time.Since(start))
		slog.Warn(
			"failed to create pagerduty alert request",
			"event", "DATABASE_ALERT_PAGERDUTY_FAILED",
			"action", item.action,
			"alert_id", item.alert.ID,
			"error", err,
		)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		n.observe(item.action, "failed", time.Since(start))
		slog.Warn(
			"pagerduty alert delivery failed",
			"event", "DATABASE_ALERT_PAGERDUTY_FAILED",
			"action", item.action,
			"alert_id", item.alert.ID,
			"alert_type", item.alert.AlertType,
			"error", err,
		)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		n.observe(item.action, "failed", time.Since(start))
		slog.Warn(
			"pagerduty alert returned non-success status",
			"event", "DATABASE_ALERT_PAGERDUTY_FAILED",
			"action", item.action,
			"alert_id", item.alert.ID,
			"alert_type", item.alert.AlertType,
			"status_code", resp.StatusCode,
		)
		return
	}

	n.observe(item.action, "sent", time.Since(start))
	if item.action == "trigger" && n.controller != nil {
		n.controller.MarkDelivered(context.Background(), []domainsystem.Alert{item.alert})
	}
	if item.action == "trigger" {
		n.maybeCreateRepeatTriggerNote(item)
	}
}

func (n *Notifier) maybeCreateLifecycleNote(item deliveryEvent) {
	if n.apiClient == nil || n.fromEmail == "" || n.stateStore == nil {
		n.observe(item.action+"_note", "skipped", 0)
		return
	}

	state, found, err := n.stateStore.FindNotificationState(context.Background(), item.alert.ID, "pagerduty")
	if err != nil {
		n.observe(item.action+"_note", "failed", 0)
		slog.Warn(
			"pagerduty note lookup failed",
			"event", "DATABASE_ALERT_PAGERDUTY_NOTE_LOOKUP_FAILED",
			"action", item.action,
			"alert_id", item.alert.ID,
			"alert_type", item.alert.AlertType,
			"error", err,
		)
		return
	}
	if !found || state.RemoteResourceID == nil || strings.TrimSpace(*state.RemoteResourceID) == "" {
		n.observe(item.action+"_note", "skipped", 0)
		return
	}

	content := buildLifecycleNote(item.action, item.alert, n.alertURLBase)
	start := time.Now()
	if err := n.apiClient.CreateIncidentNote(context.Background(), strings.TrimSpace(*state.RemoteResourceID), n.fromEmail, content); err != nil {
		n.observe(item.action+"_note", "failed", time.Since(start))
		slog.Warn(
			"pagerduty incident note failed",
			"event", "DATABASE_ALERT_PAGERDUTY_NOTE_FAILED",
			"action", item.action,
			"alert_id", item.alert.ID,
			"alert_type", item.alert.AlertType,
			"incident_id", *state.RemoteResourceID,
			"error", err,
		)
		return
	}
	n.observe(item.action+"_note", "sent", time.Since(start))
}

func (n *Notifier) maybeCreateRepeatTriggerNote(item deliveryEvent) {
	if n.apiClient == nil || n.fromEmail == "" || n.stateStore == nil {
		n.observe("trigger_note", "skipped", 0)
		return
	}

	state, found, err := n.stateStore.FindNotificationState(context.Background(), item.alert.ID, "pagerduty")
	if err != nil {
		n.observe("trigger_note", "failed", 0)
		slog.Warn(
			"pagerduty repeat note lookup failed",
			"event", "DATABASE_ALERT_PAGERDUTY_REPEAT_NOTE_LOOKUP_FAILED",
			"alert_id", item.alert.ID,
			"alert_type", item.alert.AlertType,
			"error", err,
		)
		return
	}
	if !found || state.RemoteResourceID == nil || strings.TrimSpace(*state.RemoteResourceID) == "" {
		n.observe("trigger_note", "skipped", 0)
		return
	}

	content := buildRepeatTriggerNote(item.alert, state, n.alertURLBase)
	start := time.Now()
	if err := n.apiClient.CreateIncidentNote(context.Background(), strings.TrimSpace(*state.RemoteResourceID), n.fromEmail, content); err != nil {
		n.observe("trigger_note", "failed", time.Since(start))
		slog.Warn(
			"pagerduty repeat incident note failed",
			"event", "DATABASE_ALERT_PAGERDUTY_REPEAT_NOTE_FAILED",
			"alert_id", item.alert.ID,
			"alert_type", item.alert.AlertType,
			"incident_id", *state.RemoteResourceID,
			"error", err,
		)
		return
	}
	n.observe("trigger_note", "sent", time.Since(start))
}

func (n *Notifier) correlateIncident(ctx context.Context, incidentID string, incidentURL string) error {
	if n.apiClient == nil || n.stateStore == nil {
		return nil
	}
	start := time.Now()
	alerts, err := n.apiClient.ListIncidentAlerts(ctx, incidentID)
	if err != nil {
		n.observe("correlate", "failed", time.Since(start))
		return err
	}

	correlated := 0
	for _, item := range alerts {
		alertID, ok := localAlertID(item)
		if !ok {
			continue
		}
		params, err := domainsystem.NewAlertNotificationStateRemoteResourceParams(domainsystem.AlertNotificationStateRemoteResourceParams{
			AlertID:          alertID,
			Channel:          "pagerduty",
			RemoteResourceID: incidentID,
			RemoteResourceURL: firstNonEmpty(
				incidentURL,
				item.Incident.HTMLURL,
			),
		})
		if err != nil {
			n.observe("correlate", "failed", time.Since(start))
			return err
		}
		_, updated, err := n.stateStore.SetNotificationStateRemoteResource(ctx, params)
		if err != nil {
			n.observe("correlate", "failed", time.Since(start))
			return err
		}
		if updated {
			correlated++
		}
	}

	if correlated == 0 {
		n.observe("correlate", "ignored", time.Since(start))
		return nil
	}
	n.observe("correlate", "sent", time.Since(start))
	return nil
}

func (n *Notifier) observe(action string, status string, dur time.Duration) {
	if n.metrics != nil {
		n.metrics.ObserveAlertPagerDuty(action, status, dur)
	}
}

func newAPIClient(baseURL string, token string, client *http.Client) *apiClient {
	token = strings.TrimSpace(token)
	if token == "" || client == nil {
		return nil
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultAPIURL
	}
	return &apiClient{
		baseURL: baseURL,
		token:   token,
		client:  client,
	}
}

func (c *apiClient) ListIncidentAlerts(ctx context.Context, incidentID string) ([]incidentAlert, error) {
	incidentID = strings.TrimSpace(incidentID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/incidents/%s/alerts", c.baseURL, incidentID), nil)
	if err != nil {
		return nil, err
	}
	c.setCommonHeaders(req)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("list incident alerts: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var out incidentAlertsResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Alerts, nil
}

func (c *apiClient) CreateIncidentNote(ctx context.Context, incidentID string, fromEmail string, content string) error {
	body, err := json.Marshal(map[string]any{
		"note": map[string]string{
			"content": strings.TrimSpace(content),
		},
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/incidents/%s/notes", c.baseURL, strings.TrimSpace(incidentID)), bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.setCommonHeaders(req)
	req.Header.Set("From", strings.TrimSpace(fromEmail))

	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		responseBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("create incident note: status=%d body=%s", resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return nil
}

func (c *apiClient) setCommonHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.pagerduty+json;version=2")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Token token=%s", c.token))
}

func (h *webhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(r.Header.Get(webhookSecretHeaderName))), []byte(h.secret)) != 1 {
		h.observe("webhook", "unauthorized", 0)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	defer r.Body.Close()
	var payload pagerDutyWebhookEnvelope
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&payload); err != nil {
		h.observe("webhook", "invalid", 0)
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	incidentID, incidentURL := extractIncidentReference(payload)
	if incidentID == "" {
		h.observe("correlate", "ignored", 0)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ignored"))
		return
	}

	if err := h.correlate(r.Context(), incidentID, incidentURL); err != nil {
		slog.Warn(
			"pagerduty incident correlation failed",
			"event", "DATABASE_ALERT_PAGERDUTY_CORRELATION_FAILED",
			"incident_id", incidentID,
			"error", err,
		)
		http.Error(w, "correlation failed", http.StatusBadGateway)
		return
	}

	h.observe("webhook", "accepted", 0)
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte("accepted"))
}

func buildPayload(action string, routingKey string, alertURLBase string, runbookURL string, alert domainsystem.Alert) payload {
	out := payload{
		RoutingKey:  routingKey,
		EventAction: action,
		DedupKey:    dedupKey(alert.ID),
		Client:      "vms-database",
	}
	if alertURL := alertURLValue(alertURLBase, alert.ID); alertURL != "" {
		out.ClientURL = alertURL
	}
	if action != "trigger" {
		return out
	}

	rendered := alerttemplate.RenderSingle(alert)
	out.Payload = &eventPayload{
		Summary:       rendered.Subject,
		Source:        sourceValue(alert),
		Severity:      pagerDutySeverity(alert.Severity),
		Component:     componentValue(alert),
		Group:         "system_alerts",
		Class:         alert.AlertType,
		CustomDetails: customDetails(alert),
	}
	out.Links = buildLinks(alertURLBase, runbookURL, alert.ID)
	return out
}

func dedupKey(alertID uint64) string {
	return fmt.Sprintf("system-alert:%d", alertID)
}

func dedupKeyPrefix() string {
	return "system-alert:"
}

func alertURLValue(base string, alertID uint64) string {
	if strings.TrimSpace(base) == "" {
		return ""
	}
	return fmt.Sprintf("%s/%d", strings.TrimRight(base, "/"), alertID)
}

func buildLinks(alertURLBase string, runbookURL string, alertID uint64) []eventLink {
	out := make([]eventLink, 0, 2)
	if alertURL := alertURLValue(alertURLBase, alertID); alertURL != "" {
		out = append(out, eventLink{
			Href: alertURL,
			Text: fmt.Sprintf("VMS alert #%d", alertID),
		})
	}
	if strings.TrimSpace(runbookURL) != "" {
		out = append(out, eventLink{
			Href: strings.TrimSpace(runbookURL),
			Text: "VMS runbook",
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sourceValue(alert domainsystem.Alert) string {
	if strings.TrimSpace(alert.Source) != "" {
		return strings.TrimSpace(alert.Source)
	}
	return "vms-database"
}

func componentValue(alert domainsystem.Alert) string {
	if alert.ResourceType != nil && alert.ResourceID != nil {
		return fmt.Sprintf("%s:%d", *alert.ResourceType, *alert.ResourceID)
	}
	if alert.ResourceType != nil {
		return *alert.ResourceType
	}
	return ""
}

func customDetails(alert domainsystem.Alert) map[string]any {
	out := map[string]any{
		"alert_id":   alert.ID,
		"alert_type": alert.AlertType,
		"severity":   alert.Severity,
		"title":      alert.Title,
		"message":    alert.Message,
		"source":     alert.Source,
		"created_at": alert.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at": alert.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if alert.ResourceType != nil {
		out["resource_type"] = *alert.ResourceType
	}
	if alert.ResourceID != nil {
		out["resource_id"] = *alert.ResourceID
	}
	if alert.AcknowledgedBy != nil {
		out["acknowledged_by"] = *alert.AcknowledgedBy
	}
	if alert.AcknowledgedAt != nil {
		out["acknowledged_at"] = alert.AcknowledgedAt.UTC().Format(time.RFC3339)
	}
	if alert.ResolvedAt != nil {
		out["resolved_at"] = alert.ResolvedAt.UTC().Format(time.RFC3339)
	}
	out["acknowledged"] = alert.Acknowledged
	out["resolved"] = alert.Resolved
	return out
}

func pagerDutySeverity(value domainsystem.AlertSeverity) string {
	switch value {
	case domainsystem.AlertSeverityCritical:
		return "critical"
	case domainsystem.AlertSeverityHigh:
		return "error"
	case domainsystem.AlertSeverityMedium:
		return "warning"
	default:
		return "info"
	}
}

func extractIncidentReference(payload pagerDutyWebhookEnvelope) (string, string) {
	if value := strings.TrimSpace(payload.Event.Data.Incident.ID); value != "" {
		return value, strings.TrimSpace(payload.Event.Data.Incident.HTMLURL)
	}
	return strings.TrimSpace(payload.Event.Data.ID), strings.TrimSpace(payload.Event.Data.HTMLURL)
}

func localAlertID(item incidentAlert) (uint64, bool) {
	if value := strings.TrimSpace(item.AlertKey); strings.HasPrefix(value, dedupKeyPrefix()) {
		parsed, err := strconv.ParseUint(strings.TrimPrefix(value, dedupKeyPrefix()), 10, 64)
		if err == nil && parsed > 0 {
			return parsed, true
		}
	}
	if item.Body.Details == nil {
		return 0, false
	}
	value, ok := item.Body.Details["alert_id"]
	if !ok {
		return 0, false
	}
	switch typed := value.(type) {
	case float64:
		if typed > 0 {
			return uint64(typed), true
		}
	case string:
		parsed, err := strconv.ParseUint(strings.TrimSpace(typed), 10, 64)
		if err == nil && parsed > 0 {
			return parsed, true
		}
	case json.Number:
		parsed, err := typed.Int64()
		if err == nil && parsed > 0 {
			return uint64(parsed), true
		}
	}
	return 0, false
}

func buildLifecycleNote(action string, alert domainsystem.Alert, alertURLBase string) string {
	var builder strings.Builder
	switch action {
	case "acknowledge":
		builder.WriteString("VMS alert acknowledged")
		if alert.AcknowledgedBy != nil {
			builder.WriteString(fmt.Sprintf(" by user #%d", *alert.AcknowledgedBy))
		}
		builder.WriteString(".")
		if alert.AcknowledgedAt != nil {
			builder.WriteString("\nTime (UTC): ")
			builder.WriteString(alert.AcknowledgedAt.UTC().Format(time.RFC3339))
		}
	case "resolve":
		builder.WriteString("VMS alert resolved.")
		if alert.ResolvedAt != nil {
			builder.WriteString("\nTime (UTC): ")
			builder.WriteString(alert.ResolvedAt.UTC().Format(time.RFC3339))
		}
	default:
		builder.WriteString("VMS alert lifecycle updated.")
	}
	builder.WriteString("\nAlert: #")
	builder.WriteString(strconv.FormatUint(alert.ID, 10))
	builder.WriteString(" ")
	builder.WriteString(strings.TrimSpace(alert.Title))
	builder.WriteString("\nSeverity: ")
	builder.WriteString(string(alert.Severity))
	if alertURL := alertURLValue(alertURLBase, alert.ID); alertURL != "" {
		builder.WriteString("\nVMS URL: ")
		builder.WriteString(alertURL)
	}
	return builder.String()
}

func buildRepeatTriggerNote(alert domainsystem.Alert, state domainsystem.AlertNotificationState, alertURLBase string) string {
	var builder strings.Builder
	builder.WriteString("VMS alert re-notified.")
	builder.WriteString("\nAlert: #")
	builder.WriteString(strconv.FormatUint(alert.ID, 10))
	builder.WriteString(" ")
	builder.WriteString(strings.TrimSpace(alert.Title))
	builder.WriteString("\nType: ")
	builder.WriteString(strings.TrimSpace(alert.AlertType))
	builder.WriteString("\nSeverity: ")
	builder.WriteString(string(alert.Severity))
	builder.WriteString("\nNotification count: ")
	builder.WriteString(strconv.FormatUint(state.NotificationCount, 10))
	builder.WriteString("\nUpdated at (UTC): ")
	builder.WriteString(alert.UpdatedAt.UTC().Format(time.RFC3339))
	if strings.TrimSpace(alert.Message) != "" {
		builder.WriteString("\nMessage: ")
		builder.WriteString(strings.TrimSpace(alert.Message))
	}
	if alertURL := alertURLValue(alertURLBase, alert.ID); alertURL != "" {
		builder.WriteString("\nVMS URL: ")
		builder.WriteString(alertURL)
	}
	return builder.String()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return ""
}
