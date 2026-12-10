package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	alertdigest "github.com/macielcr7/vms-database/internal/infra/notification/digest"
	alertsuppression "github.com/macielcr7/vms-database/internal/infra/notification/suppression"
	alerttemplate "github.com/macielcr7/vms-database/internal/infra/notification/template"
)

type Config struct {
	Enabled            bool
	WebhookURL         string
	Channel            string
	Timeout            time.Duration
	QueueSize          int
	DigestWindow       time.Duration
	DigestMaxItems     int
	NotifyAcknowledged bool
	NotifyResolved     bool
	ReNotifyWindow     time.Duration
	StateStore         portssystem.AlertNotificationStateRepository
}

type metricsObserver interface {
	ObserveAlertSlack(status string, dur time.Duration)
}

type Notifier struct {
	webhookURL         string
	channel            string
	client             *http.Client
	dispatcher         *alertdigest.Dispatcher
	controller         *alertsuppression.Controller
	metrics            metricsObserver
	lifecycleQueue     chan lifecycleEvent
	lifecycleWG        sync.WaitGroup
	lifecycleMu        sync.RWMutex
	lifecycleClosed    bool
	notifyAcknowledged bool
	notifyResolved     bool
}

type lifecycleEvent struct {
	action string
	alert  domainsystem.Alert
}

type payload struct {
	Text    string  `json:"text"`
	Channel string  `json:"channel,omitempty"`
	Blocks  []block `json:"blocks,omitempty"`
}

type block struct {
	Type string     `json:"type"`
	Text *textBlock `json:"text,omitempty"`
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func New(cfg Config, observer metricsObserver) (*Notifier, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	webhookURL := strings.TrimSpace(cfg.WebhookURL)
	if webhookURL == "" {
		return nil, fmt.Errorf("ALERT_SLACK_WEBHOOK_URL is required when ALERT_SLACK_ENABLED=true")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = 100
	}
	digestWindow := cfg.DigestWindow
	if digestWindow == 0 {
		digestWindow = 15 * time.Second
	}
	digestMaxItems := cfg.DigestMaxItems
	if digestMaxItems <= 0 {
		digestMaxItems = 10
	}

	notifier := &Notifier{
		webhookURL:         webhookURL,
		channel:            strings.TrimSpace(cfg.Channel),
		client:             &http.Client{Timeout: timeout},
		metrics:            observer,
		lifecycleQueue:     make(chan lifecycleEvent, queueSize),
		notifyAcknowledged: cfg.NotifyAcknowledged,
		notifyResolved:     cfg.NotifyResolved,
		controller: alertsuppression.New(cfg.StateStore, alertsuppression.Config{
			Channel:        "slack",
			ReNotifyWindow: cfg.ReNotifyWindow,
		}),
	}
	notifier.dispatcher = alertdigest.New(queueSize, digestWindow, digestMaxItems, notifier.deliverBatch)
	notifier.lifecycleWG.Add(1)
	go notifier.lifecycleWorker()
	return notifier, nil
}

func (n *Notifier) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	if n == nil {
		return
	}
	if n.controller != nil && !n.controller.ShouldNotify(context.Background(), alert) {
		n.observe("suppressed", 0)
		return
	}
	if n.dispatcher.Enqueue(alert) {
		n.observe("enqueued", 0)
		return
	}
	n.observe("dropped", 0)
	slog.Warn(
		"slack alert queue full; dropping notification",
		"event", "DATABASE_ALERT_SLACK_DROPPED",
		"alert_id", alert.ID,
		"alert_type", alert.AlertType,
	)
}

func (n *Notifier) NotifyAlertAcknowledged(_ context.Context, alert domainsystem.Alert) {
	if n == nil || !n.notifyAcknowledged {
		return
	}
	n.enqueueLifecycle("acknowledged", alert)
}

func (n *Notifier) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	if n == nil || !n.notifyResolved {
		return
	}
	n.enqueueLifecycle("resolved", alert)
}

func (n *Notifier) Shutdown(ctx context.Context) error {
	if n == nil {
		return nil
	}
	if err := n.dispatcher.Shutdown(ctx); err != nil {
		return err
	}
	n.lifecycleMu.Lock()
	if !n.lifecycleClosed {
		n.lifecycleClosed = true
		close(n.lifecycleQueue)
	}
	n.lifecycleMu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		n.lifecycleWG.Wait()
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (n *Notifier) deliverBatch(alerts []domainsystem.Alert) {
	if n.controller != nil {
		alerts = n.controller.Collapse(alerts)
	}
	if len(alerts) == 0 {
		return
	}

	body, err := json.Marshal(buildPayload(alerts, n.channel))
	if err != nil {
		n.observe("failed", 0)
		slog.Warn(
			"failed to marshal slack alert payload",
			"event", "DATABASE_ALERT_SLACK_FAILED",
			"batch_size", len(alerts),
			"error", err,
		)
		return
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, n.webhookURL, bytes.NewReader(body))
	if err != nil {
		n.observe("failed", time.Since(start))
		slog.Warn(
			"failed to create slack alert request",
			"event", "DATABASE_ALERT_SLACK_FAILED",
			"batch_size", len(alerts),
			"error", err,
		)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		n.observe("failed", time.Since(start))
		slog.Warn(
			"slack alert delivery failed",
			"event", "DATABASE_ALERT_SLACK_FAILED",
			"batch_size", len(alerts),
			"error", err,
		)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		n.observe("failed", time.Since(start))
		slog.Warn(
			"slack alert returned non-success status",
			"event", "DATABASE_ALERT_SLACK_FAILED",
			"batch_size", len(alerts),
			"status_code", resp.StatusCode,
		)
		return
	}

	n.observe("sent", time.Since(start))
	if n.controller != nil {
		n.controller.MarkDelivered(context.Background(), alerts)
	}
}

func (n *Notifier) observe(status string, dur time.Duration) {
	if n.metrics != nil {
		n.metrics.ObserveAlertSlack(status, dur)
	}
}

func (n *Notifier) enqueueLifecycle(action string, alert domainsystem.Alert) {
	n.lifecycleMu.RLock()
	if n.lifecycleClosed {
		n.lifecycleMu.RUnlock()
		n.observe("dropped", 0)
		return
	}
	ch := n.lifecycleQueue
	n.lifecycleMu.RUnlock()

	select {
	case ch <- lifecycleEvent{action: action, alert: alert}:
		n.observe("enqueued", 0)
	default:
		n.observe("dropped", 0)
		slog.Warn(
			"slack lifecycle queue full; dropping notification",
			"event", "DATABASE_ALERT_SLACK_DROPPED",
			"action", action,
			"alert_id", alert.ID,
			"alert_type", alert.AlertType,
		)
	}
}

func (n *Notifier) lifecycleWorker() {
	defer n.lifecycleWG.Done()
	for item := range n.lifecycleQueue {
		n.deliverLifecycle(item.action, item.alert)
	}
}

func (n *Notifier) deliverLifecycle(action string, alert domainsystem.Alert) {
	rendered := alerttemplate.RenderLifecycle(action, alert)
	body, err := json.Marshal(payload{
		Text:    rendered.Subject,
		Channel: n.channel,
		Blocks: []block{
			{
				Type: "section",
				Text: &textBlock{Type: "mrkdwn", Text: "*" + rendered.Headline + "*"},
			},
			{
				Type: "section",
				Text: &textBlock{Type: "mrkdwn", Text: strings.Join(rendered.Details, "\n")},
			},
		},
	})
	if err != nil {
		n.observe("failed", 0)
		return
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, n.webhookURL, bytes.NewReader(body))
	if err != nil {
		n.observe("failed", time.Since(start))
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.client.Do(req)
	if err != nil {
		n.observe("failed", time.Since(start))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		n.observe("failed", time.Since(start))
		return
	}
	n.observe("sent", time.Since(start))
}

func buildPayload(alerts []domainsystem.Alert, channel string) payload {
	if len(alerts) == 1 {
		rendered := alerttemplate.RenderSingle(alerts[0])
		return payload{
			Text:    rendered.Subject,
			Channel: channel,
			Blocks: []block{
				{
					Type: "section",
					Text: &textBlock{Type: "mrkdwn", Text: "*" + rendered.Headline + "*"},
				},
				{
					Type: "section",
					Text: &textBlock{Type: "mrkdwn", Text: strings.Join(rendered.Details, "\n")},
				},
			},
		}
	}

	rendered := alerttemplate.RenderDigest(alerts)
	sections := []block{
		{
			Type: "section",
			Text: &textBlock{Type: "mrkdwn", Text: "*" + rendered.Subject + "*\n" + rendered.Summary},
		},
	}
	if len(rendered.Lines) > 0 {
		sections = append(sections, block{
			Type: "section",
			Text: &textBlock{Type: "mrkdwn", Text: strings.Join(rendered.Lines, "\n")},
		})
	}
	return payload{
		Text:    rendered.Subject,
		Channel: channel,
		Blocks:  sections,
	}
}
