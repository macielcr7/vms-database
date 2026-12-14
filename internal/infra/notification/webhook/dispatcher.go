package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	"github.com/macielcr7/vms-database/internal/infra/notification/workqueue"
)

const (
	retriesPerPoll = 20
	retryLease     = time.Minute
	// This leaves room for a managed HTTP timeout of up to 30 seconds and persistence
	// while keeping the entire attempt, including claim acquisition, inside the lease.
	retryWorkTimeout = 45 * time.Second
)

type Config struct {
	Enabled                 bool
	URL                     string
	BearerToken             string
	Secret                  string
	Timeout                 time.Duration
	QueueSize               int
	RetryPollInterval       time.Duration
	AlertWebhookMinSeverity domainsystem.AlertSeverity
}

type metricsObserver interface {
	ObserveAlertWebhook(action string, status string, dur time.Duration)
}

type Dispatcher struct {
	envTarget *deliveryTarget
	repo      webhookRepository
	client    *http.Client
	queue     *workqueue.Worker[deliveryEvent]
	metrics   metricsObserver
	retryPoll time.Duration
}

type payload struct {
	Event  string       `json:"event"`
	SentAt time.Time    `json:"sent_at"`
	Alert  alertPayload `json:"alert"`
}

type testPayload struct {
	Event  string            `json:"event"`
	SentAt time.Time         `json:"sent_at"`
	Test   testPayloadFields `json:"test"`
}

type testPayloadFields struct {
	Kind         string `json:"kind"`
	EndpointID   uint64 `json:"endpoint_id"`
	EndpointName string `json:"endpoint_name"`
	Message      string `json:"message"`
}

type alertPayload struct {
	ID             uint64                     `json:"id"`
	AlertType      string                     `json:"alert_type"`
	Severity       domainsystem.AlertSeverity `json:"severity"`
	Title          string                     `json:"title"`
	Message        string                     `json:"message"`
	Source         string                     `json:"source"`
	ResourceType   *string                    `json:"resource_type,omitempty"`
	ResourceID     *uint64                    `json:"resource_id,omitempty"`
	Acknowledged   bool                       `json:"acknowledged"`
	AcknowledgedBy *uint64                    `json:"acknowledged_by,omitempty"`
	AcknowledgedAt *time.Time                 `json:"acknowledged_at,omitempty"`
	Resolved       bool                       `json:"resolved"`
	ResolvedAt     *time.Time                 `json:"resolved_at,omitempty"`
	CreatedAt      time.Time                  `json:"created_at"`
	UpdatedAt      time.Time                  `json:"updated_at"`
}

type deliveryEvent struct {
	name  string
	alert domainsystem.Alert
}

type deliveryTarget struct {
	EndpointID       *uint64
	Name             string
	URL              string
	Scope            domainsystem.WebhookDeliveryScope
	BearerToken      string
	Secret           string
	Timeout          time.Duration
	RetryMaxAttempts uint32
	RetryBackoff     time.Duration
	MinSeverity      domainsystem.AlertSeverity
}

type retryClaim struct {
	id        uint64
	claimedAt time.Time
}

type webhookRepository interface {
	ListActiveWebhookDispatchTargets(ctx context.Context) ([]domainsystem.WebhookDispatchTarget, error)
	GetWebhookDispatchTarget(ctx context.Context, endpointID uint64) (domainsystem.WebhookDispatchTarget, error)
	RecordWebhookDelivery(ctx context.Context, p portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error)
	ClaimDueWebhookDelivery(ctx context.Context, lease time.Duration) (domainsystem.WebhookDelivery, bool, error)
	FinalizeWebhookDeliveryRetry(ctx context.Context, id uint64, claimedAt time.Time, lease time.Duration, outcome *portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error)
}

func New(cfg Config, repo webhookRepository, observer metricsObserver) (*Dispatcher, error) {
	if !cfg.Enabled && repo == nil {
		return nil, nil
	}

	var envTarget *deliveryTarget
	url := strings.TrimSpace(cfg.URL)
	if cfg.Enabled && url == "" {
		return nil, fmt.Errorf("ALERT_WEBHOOK_URL is required when ALERT_WEBHOOK_ENABLED=true")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = 100
	}
	retryPoll := cfg.RetryPollInterval
	if retryPoll <= 0 {
		retryPoll = time.Second
	}
	if cfg.Enabled {
		envTarget = &deliveryTarget{
			Name:        "Webhook por ambiente",
			URL:         url,
			Scope:       domainsystem.WebhookDeliveryScopeEnvironment,
			BearerToken: strings.TrimSpace(cfg.BearerToken),
			Secret:      strings.TrimSpace(cfg.Secret),
			Timeout:     timeout,
			MinSeverity: cfg.AlertWebhookMinSeverity,
		}
	}

	dispatcher := &Dispatcher{
		envTarget: envTarget,
		repo:      repo,
		client:    &http.Client{},
		metrics:   observer,
		retryPoll: retryPoll,
	}
	dispatcher.queue = workqueue.Start(queueSize, dispatcher.worker)
	return dispatcher, nil
}

func (d *Dispatcher) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	d.enqueue("opened", alert)
}

func (d *Dispatcher) NotifyAlertEscalated(_ context.Context, alert domainsystem.Alert) {
	d.enqueue("escalated", alert)
}

func (d *Dispatcher) NotifyAlertAcknowledged(_ context.Context, alert domainsystem.Alert) {
	d.enqueue("acknowledged", alert)
}

func (d *Dispatcher) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	d.enqueue("resolved", alert)
}

func (d *Dispatcher) SendManagedTest(ctx context.Context, endpointID uint64) (domainsystem.WebhookDelivery, error) {
	if d == nil || d.repo == nil {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("webhook repository is required")
	}
	if endpointID == 0 {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("endpoint_id must be > 0")
	}

	targetConfig, err := d.repo.GetWebhookDispatchTarget(ctx, endpointID)
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	body, err := json.Marshal(testPayload{
		Event:  "system.webhook.test",
		SentAt: time.Now().UTC(),
		Test: testPayloadFields{
			Kind:         "manual",
			EndpointID:   targetConfig.EndpointID,
			EndpointName: targetConfig.Name,
			Message:      "Teste manual disparado a partir do VMS.",
		},
	})
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	target := toDeliveryTarget(targetConfig)
	maxAttempts := uint32(1)
	if target.Scope == domainsystem.WebhookDeliveryScopeManaged {
		maxAttempts += target.RetryMaxAttempts
	}
	return d.deliverRequest(ctx, d.queue.Context(), "test", 0, "system.webhook.test", body, target, 1, maxAttempts, nil), nil
}

func (d *Dispatcher) SendManagedAlertEvent(ctx context.Context, endpointID uint64, webhookEvent string, alert domainsystem.Alert) (domainsystem.WebhookDelivery, error) {
	if d == nil || d.repo == nil {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("webhook repository is required")
	}
	if endpointID == 0 {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("endpoint_id must be > 0")
	}
	webhookEvent = strings.ToLower(strings.TrimSpace(webhookEvent))
	if !domainsystem.IsAlertWebhookEvent(webhookEvent) {
		return domainsystem.WebhookDelivery{}, fmt.Errorf("webhook_event is not retryable")
	}

	targetConfig, err := d.repo.GetWebhookDispatchTarget(ctx, endpointID)
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	body, err := marshalAlertPayload(webhookEvent, alert)
	if err != nil {
		return domainsystem.WebhookDelivery{}, err
	}
	target := toDeliveryTarget(targetConfig)
	maxAttempts := uint32(1)
	if target.Scope == domainsystem.WebhookDeliveryScopeManaged {
		maxAttempts += target.RetryMaxAttempts
	}
	return d.deliverRequest(ctx, d.queue.Context(), "retry", alert.ID, webhookEvent, body, target, 1, maxAttempts, nil), nil
}

func (d *Dispatcher) enqueue(action string, alert domainsystem.Alert) {
	if d == nil {
		return
	}

	switch d.queue.Enqueue(deliveryEvent{name: action, alert: alert}) {
	case workqueue.Accepted:
		d.observe(action, "enqueued", 0)
	case workqueue.Closed:
		d.observe(action, "dropped", 0)
	case workqueue.Full:
		d.observe(action, "dropped", 0)
		slog.Warn(
			"alert webhook queue full; dropping notification",
			"event", "DATABASE_ALERT_WEBHOOK_DROPPED",
			"webhook_action", action,
			"alert_id", alert.ID,
			"alert_type", alert.AlertType,
		)
	}
}

func (d *Dispatcher) Shutdown(ctx context.Context) error {
	if d == nil {
		return nil
	}

	d.queue.Stop()
	return d.queue.Wait(ctx)
}

func (d *Dispatcher) worker(ctx context.Context, events <-chan deliveryEvent, stopping <-chan struct{}) {
	if d.repo != nil {
		retryDone := make(chan struct{})
		go func() {
			defer close(retryDone)
			d.retryWorker(ctx, stopping)
		}()
		defer func() { <-retryDone }()
	}
	for event := range events {
		if ctx.Err() != nil {
			d.observe(event.name, "dropped", 0)
			continue
		}
		d.deliver(ctx, event)
	}
}

func (d *Dispatcher) retryWorker(ctx context.Context, stopping <-chan struct{}) {
	ticker := time.NewTicker(d.retryPoll)
	defer ticker.Stop()

	for {
		select {
		case <-stopping:
			return
		case <-ticker.C:
			for range retriesPerPoll {
				select {
				case <-stopping:
					return
				default:
				}
				if !d.processDueRetry(ctx) {
					break
				}
			}
		}
	}
}

func (d *Dispatcher) processDueRetry(ctx context.Context) bool {
	attemptCtx, cancel := context.WithTimeout(ctx, retryWorkTimeout)
	defer cancel()
	delivery, reclaimed, err := d.repo.ClaimDueWebhookDelivery(attemptCtx, retryLease)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn(
				"failed to claim webhook retry",
				"event", "DATABASE_ALERT_WEBHOOK_FAILED",
				"error", err,
			)
		}
		return false
	}
	if delivery.RetryClaimedAt == nil {
		return false
	}

	if reclaimed {
		d.observe("retry", "resumed", 0)
	}
	d.retryClaimedDelivery(attemptCtx, delivery)
	return true
}

func (d *Dispatcher) retryClaimedDelivery(ctx context.Context, delivery domainsystem.WebhookDelivery) {
	claim := &retryClaim{id: delivery.ID, claimedAt: *delivery.RetryClaimedAt}
	if delivery.EndpointID == nil || *delivery.EndpointID == 0 || delivery.PayloadJSON == nil || strings.TrimSpace(*delivery.PayloadJSON) == "" {
		d.finalizeRetry(ctx, claim, nil)
		return
	}

	targetConfig, err := d.repo.GetWebhookDispatchTarget(ctx, *delivery.EndpointID)
	if err != nil {
		slog.Warn(
			"failed to resolve retry webhook target",
			"event", "DATABASE_ALERT_WEBHOOK_FAILED",
			"delivery_id", delivery.ID,
			"endpoint_id", *delivery.EndpointID,
			"error", err,
		)
		return
	}

	target := toDeliveryTarget(targetConfig)
	attemptNumber := delivery.AttemptNumber + 1
	if attemptNumber == 0 {
		attemptNumber = 1
	}
	maxAttempts := delivery.MaxAttempts
	if maxAttempts == 0 || maxAttempts < attemptNumber {
		maxAttempts = attemptNumber
	}
	d.deliverRequest(ctx, ctx, "retry", delivery.AlertID, delivery.WebhookEvent, []byte(*delivery.PayloadJSON), target, attemptNumber, maxAttempts, claim)
}

func (d *Dispatcher) deliver(ctx context.Context, event deliveryEvent) {
	alert := event.alert
	eventName := webhookEventName(event.name)
	targets, err := d.resolveTargets(ctx, alert)
	if err != nil {
		d.observe(event.name, "failed", 0)
		slog.Warn(
			"failed to resolve alert webhook targets",
			"event", "DATABASE_ALERT_WEBHOOK_FAILED",
			"webhook_action", event.name,
			"alert_id", alert.ID,
			"error", err,
		)
		return
	}
	if len(targets) == 0 {
		return
	}
	body, err := marshalAlertPayload(eventName, alert)
	if err != nil {
		d.observe(event.name, "failed", 0)
		slog.Warn(
			"failed to marshal alert webhook payload",
			"event", "DATABASE_ALERT_WEBHOOK_FAILED",
			"webhook_action", event.name,
			"alert_id", alert.ID,
			"error", err,
		)
		return
	}

	for _, target := range targets {
		if ctx.Err() != nil {
			d.observe(event.name, "dropped", 0)
			return
		}
		d.deliverToTarget(ctx, event.name, eventName, alert, body, target)
	}
}

func (d *Dispatcher) observe(action string, status string, dur time.Duration) {
	if d.metrics != nil {
		d.metrics.ObserveAlertWebhook(action, status, dur)
	}
}

func (d *Dispatcher) resolveTargets(ctx context.Context, alert domainsystem.Alert) ([]deliveryTarget, error) {
	targets := make([]deliveryTarget, 0, 4)
	if d.envTarget != nil && !alert.Severity.LessThan(d.envTarget.MinSeverity) {
		targets = append(targets, *d.envTarget)
	}
	if d.repo == nil {
		return targets, nil
	}

	items, err := d.repo.ListActiveWebhookDispatchTargets(ctx)
	if err != nil {
		return targets, err
	}
	for _, item := range items {
		if alert.Severity.LessThan(item.MinSeverity) {
			continue
		}
		timeout := time.Duration(item.TimeoutSeconds) * time.Second
		if timeout <= 0 {
			timeout = 5 * time.Second
		}
		target := toDeliveryTarget(item)
		target.Timeout = timeout
		targets = append(targets, target)
	}
	return targets, nil
}

func (d *Dispatcher) deliverToTarget(ctx context.Context, action string, eventName string, alert domainsystem.Alert, body []byte, target deliveryTarget) {
	maxAttempts := uint32(1)
	if target.Scope == domainsystem.WebhookDeliveryScopeManaged {
		maxAttempts += target.RetryMaxAttempts
	}
	d.deliverRequest(ctx, ctx, action, alert.ID, eventName, body, target, 1, maxAttempts, nil)
}

func (d *Dispatcher) deliverRequest(ctx context.Context, recordCtx context.Context, action string, alertID uint64, eventName string, body []byte, target deliveryTarget, attemptNumber uint32, maxAttempts uint32, claim *retryClaim) domainsystem.WebhookDelivery {
	start := time.Now()
	timeout := target.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	if attemptNumber == 0 {
		attemptNumber = 1
	}
	if maxAttempts == 0 || maxAttempts < attemptNumber {
		maxAttempts = attemptNumber
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, target.URL, bytes.NewReader(body))
	if err != nil {
		d.observe(action, "failed", time.Since(start))
		return d.recordDelivery(recordCtx, alertID, target, eventName, nil, time.Since(start), stringPtr(err.Error()), claim, attemptNumber, maxAttempts, nil, body)
	}
	req.Header.Set("Content-Type", "application/json")
	if target.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+target.BearerToken)
	}
	req.Header.Set("X-VMS-Event", eventName)
	if target.Secret != "" {
		timestamp := time.Now().UTC().Format(time.RFC3339)
		req.Header.Set("X-VMS-Timestamp", timestamp)
		req.Header.Set("X-VMS-Signature", buildSignature(target.Secret, timestamp, body))
	}

	resp, err := d.client.Do(req)
	duration := time.Since(start)
	if err != nil {
		d.observe(action, "failed", duration)
		return d.recordDelivery(recordCtx, alertID, target, eventName, nil, duration, stringPtr(err.Error()), claim, attemptNumber, maxAttempts, nextAttemptAtForFailure(target, attemptNumber, maxAttempts), body)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		d.observe(action, "failed", duration)
		statusCode := uint32(resp.StatusCode)
		return d.recordDelivery(recordCtx, alertID, target, eventName, &statusCode, duration, stringPtr(fmt.Sprintf("unexpected status code %d", resp.StatusCode)), claim, attemptNumber, maxAttempts, nextAttemptAtForFailure(target, attemptNumber, maxAttempts), body)
	}

	d.observe(action, "sent", duration)
	statusCode := uint32(resp.StatusCode)
	return d.recordDelivery(recordCtx, alertID, target, eventName, &statusCode, duration, nil, claim, attemptNumber, maxAttempts, nil, body)
}

func toDeliveryTarget(in domainsystem.WebhookDispatchTarget) deliveryTarget {
	timeout := time.Duration(in.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	retryBackoff := time.Duration(in.RetryBackoffSeconds) * time.Second
	if retryBackoff <= 0 {
		retryBackoff = 5 * time.Second
	}
	target := deliveryTarget{
		Name:             in.Name,
		URL:              in.URL,
		Scope:            in.Scope,
		Timeout:          timeout,
		RetryMaxAttempts: in.RetryMaxAttempts,
		RetryBackoff:     retryBackoff,
		MinSeverity:      in.MinSeverity,
	}
	if in.EndpointID > 0 {
		target.EndpointID = &in.EndpointID
	}
	if in.BearerToken != nil {
		target.BearerToken = *in.BearerToken
	}
	if in.Secret != nil {
		target.Secret = *in.Secret
	}
	return target
}

func retryBackoff(target deliveryTarget) time.Duration {
	if target.RetryBackoff > 0 {
		return target.RetryBackoff
	}
	return 5 * time.Second
}

func nextAttemptAtForFailure(target deliveryTarget, attemptNumber uint32, maxAttempts uint32) *time.Time {
	if target.Scope != domainsystem.WebhookDeliveryScopeManaged || attemptNumber >= maxAttempts {
		return nil
	}
	next := time.Now().UTC().Add(retryBackoff(target))
	return &next
}

func (d *Dispatcher) recordDelivery(ctx context.Context, alertID uint64, target deliveryTarget, webhookEvent string, httpStatus *uint32, duration time.Duration, errorMessage *string, claim *retryClaim, attemptNumber uint32, maxAttempts uint32, nextAttemptAt *time.Time, body []byte) domainsystem.WebhookDelivery {
	params := portssystem.RecordWebhookDeliveryParams{
		EndpointID:    target.EndpointID,
		EndpointName:  target.Name,
		EndpointURL:   target.URL,
		EndpointScope: target.Scope,
		AlertID:       alertID,
		WebhookEvent:  webhookEvent,
		Status:        deliveryStatusFromError(errorMessage),
		HTTPStatus:    httpStatus,
		DurationMs:    uint32(duration.Milliseconds()),
		ErrorMessage:  errorMessage,
		AttemptNumber: attemptNumber,
		MaxAttempts:   maxAttempts,
		NextAttemptAt: nextAttemptAt,
		PayloadJSON:   stringPtr(string(body)),
		AttemptedAt:   time.Now().UTC(),
	}
	if claim != nil {
		params.RetryOfDeliveryID = &claim.id
	}
	if target.Scope == domainsystem.WebhookDeliveryScopeManaged {
		params.RetryBackoffSeconds = uint32(retryBackoff(target) / time.Second)
	}

	if d.repo != nil && ctx.Err() == nil {
		if claim != nil {
			if item, err := d.finalizeRetry(ctx, claim, &params); err == nil {
				return item
			}
		} else {
			item, err := d.repo.RecordWebhookDelivery(ctx, params)
			if err == nil {
				return item
			}
			slog.Warn(
				"failed to record webhook delivery",
				"event", "DATABASE_ALERT_WEBHOOK_FAILED",
				"alert_id", alertID,
				"webhook_event", webhookEvent,
				"webhook_target", target.Name,
				"error", err,
			)
		}
	}
	return domainsystem.WebhookDelivery{
		EndpointID:          params.EndpointID,
		EndpointName:        params.EndpointName,
		EndpointURL:         params.EndpointURL,
		EndpointScope:       params.EndpointScope,
		AlertID:             params.AlertID,
		WebhookEvent:        params.WebhookEvent,
		Status:              params.Status,
		HTTPStatus:          params.HTTPStatus,
		DurationMs:          params.DurationMs,
		ErrorMessage:        params.ErrorMessage,
		RetryOfDeliveryID:   params.RetryOfDeliveryID,
		AttemptNumber:       params.AttemptNumber,
		MaxAttempts:         params.MaxAttempts,
		RetryBackoffSeconds: params.RetryBackoffSeconds,
		NextAttemptAt:       params.NextAttemptAt,
		PayloadJSON:         params.PayloadJSON,
		AttemptedAt:         params.AttemptedAt,
	}
}

func (d *Dispatcher) finalizeRetry(ctx context.Context, claim *retryClaim, outcome *portssystem.RecordWebhookDeliveryParams) (domainsystem.WebhookDelivery, error) {
	item, err := d.repo.FinalizeWebhookDeliveryRetry(ctx, claim.id, claim.claimedAt, retryLease, outcome)
	if errors.Is(err, portscommon.ErrConflict) {
		d.observe("retry", "claim_lost", 0)
	} else if err != nil && ctx.Err() == nil {
		slog.Warn(
			"failed to finalize webhook retry delivery",
			"event", "DATABASE_ALERT_WEBHOOK_FAILED",
			"delivery_id", claim.id,
			"error", err,
		)
	}
	return item, err
}

func deliveryStatusFromError(errorMessage *string) domainsystem.WebhookDeliveryStatus {
	if errorMessage != nil {
		return domainsystem.WebhookDeliveryStatusFailed
	}
	return domainsystem.WebhookDeliveryStatusSuccess
}

func stringPtr(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	out := value
	return &out
}

func webhookEventName(action string) string {
	switch strings.TrimSpace(strings.ToLower(action)) {
	case "escalated":
		return domainsystem.WebhookAlertEscalated
	case "acknowledged":
		return domainsystem.WebhookAlertAcknowledged
	case "resolved":
		return domainsystem.WebhookAlertResolved
	default:
		return domainsystem.WebhookAlertOpened
	}
}

func buildSignature(secret string, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func marshalAlertPayload(eventName string, alert domainsystem.Alert) ([]byte, error) {
	return json.Marshal(payload{
		Event:  eventName,
		SentAt: time.Now().UTC(),
		Alert: alertPayload{
			ID:             alert.ID,
			AlertType:      alert.AlertType,
			Severity:       alert.Severity,
			Title:          alert.Title,
			Message:        alert.Message,
			Source:         alert.Source,
			ResourceType:   alert.ResourceType,
			ResourceID:     alert.ResourceID,
			Acknowledged:   alert.Acknowledged,
			AcknowledgedBy: alert.AcknowledgedBy,
			AcknowledgedAt: alert.AcknowledgedAt,
			Resolved:       alert.Resolved,
			ResolvedAt:     alert.ResolvedAt,
			CreatedAt:      alert.CreatedAt,
			UpdatedAt:      alert.UpdatedAt,
		},
	})
}
