package email

import (
	"bytes"
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	alertdigest "github.com/macielcr7/vms-database/internal/infra/notification/digest"
	alertsuppression "github.com/macielcr7/vms-database/internal/infra/notification/suppression"
	alerttemplate "github.com/macielcr7/vms-database/internal/infra/notification/template"
	"github.com/macielcr7/vms-database/internal/infra/notification/workqueue"
)

type Config struct {
	Enabled            bool
	SMTPHost           string
	SMTPPort           int
	SMTPUsername       string
	SMTPPassword       string
	From               string
	To                 string
	SubjectPrefix      string
	StartTLS           bool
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
	ObserveAlertEmail(status string, dur time.Duration)
}

type Message struct {
	From    string
	To      []string
	Subject string
	Body    string
}

type sender interface {
	Send(ctx context.Context, message Message) error
}

type Notifier struct {
	from               string
	to                 []string
	subjectPrefix      string
	dispatcher         *alertdigest.Dispatcher
	controller         *alertsuppression.Controller
	metrics            metricsObserver
	sender             sender
	lifecycleQueue     *workqueue.Worker[lifecycleEvent]
	notifyAcknowledged bool
	notifyResolved     bool
}

type lifecycleEvent struct {
	action string
	alert  domainsystem.Alert
}

type smtpSender struct {
	host      string
	port      int
	username  string
	password  string
	startTLS  bool
	timeout   time.Duration
	tlsConfig *tls.Config
}

func New(cfg Config, observer metricsObserver) (*Notifier, error) {
	if !cfg.Enabled {
		return nil, nil
	}

	recipients := parseRecipients(cfg.To)
	if strings.TrimSpace(cfg.SMTPHost) == "" {
		return nil, fmt.Errorf("ALERT_EMAIL_SMTP_HOST is required when ALERT_EMAIL_ENABLED=true")
	}
	if strings.TrimSpace(cfg.From) == "" {
		return nil, fmt.Errorf("ALERT_EMAIL_FROM is required when ALERT_EMAIL_ENABLED=true")
	}
	if len(recipients) == 0 {
		return nil, fmt.Errorf("ALERT_EMAIL_TO is required when ALERT_EMAIL_ENABLED=true")
	}
	if cfg.SMTPPassword != "" && strings.TrimSpace(cfg.SMTPUsername) == "" {
		return nil, fmt.Errorf("ALERT_EMAIL_SMTP_USERNAME is required when ALERT_EMAIL_SMTP_PASSWORD is set")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	port := cfg.SMTPPort
	if port <= 0 {
		port = 587
	}
	queueSize := cfg.QueueSize
	if queueSize <= 0 {
		queueSize = 100
	}
	digestWindow := cfg.DigestWindow
	if digestWindow == 0 {
		digestWindow = 30 * time.Second
	}
	digestMaxItems := cfg.DigestMaxItems
	if digestMaxItems <= 0 {
		digestMaxItems = 10
	}

	return newWithSender(cfg, recipients, &smtpSender{
		host:     strings.TrimSpace(cfg.SMTPHost),
		port:     port,
		username: strings.TrimSpace(cfg.SMTPUsername),
		password: cfg.SMTPPassword,
		startTLS: cfg.StartTLS,
		timeout:  timeout,
		tlsConfig: &tls.Config{
			ServerName: strings.TrimSpace(cfg.SMTPHost),
			MinVersion: tls.VersionTLS12,
		},
	}, observer, queueSize, digestWindow, digestMaxItems), nil
}

func newWithSender(cfg Config, recipients []string, mailSender sender, observer metricsObserver, queueSize int, digestWindow time.Duration, digestMaxItems int) *Notifier {
	notifier := &Notifier{
		from:               strings.TrimSpace(cfg.From),
		to:                 recipients,
		subjectPrefix:      strings.TrimSpace(cfg.SubjectPrefix),
		metrics:            observer,
		sender:             mailSender,
		notifyAcknowledged: cfg.NotifyAcknowledged,
		notifyResolved:     cfg.NotifyResolved,
		controller: alertsuppression.New(cfg.StateStore, alertsuppression.Config{
			Channel:        "email",
			ReNotifyWindow: cfg.ReNotifyWindow,
		}),
	}
	notifier.dispatcher = alertdigest.New(queueSize, digestWindow, digestMaxItems, notifier.deliverBatch)
	notifier.lifecycleQueue = workqueue.Start(queueSize, notifier.lifecycleWorker)
	return notifier
}

func (n *Notifier) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	n.enqueueAlert(alert)
}

func (n *Notifier) NotifyAlertEscalated(_ context.Context, alert domainsystem.Alert) {
	n.enqueueAlert(alerttemplate.Escalated(alert))
}

func (n *Notifier) enqueueAlert(alert domainsystem.Alert) {
	if n == nil {
		return
	}
	if n.controller != nil && !n.controller.ShouldNotify(n.dispatcher.Context(), alert) {
		n.observe("suppressed", 0)
		return
	}
	if n.dispatcher.Enqueue(alert) {
		n.observe("enqueued", 0)
		return
	}
	n.observe("dropped", 0)
	slog.Warn(
		"email alert queue full; dropping notification",
		"event", "DATABASE_ALERT_EMAIL_DROPPED",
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
	n.lifecycleQueue.Stop()
	digestErr := n.dispatcher.Shutdown(ctx)
	lifecycleErr := n.lifecycleQueue.Wait(ctx)
	if digestErr != nil {
		return digestErr
	}
	return lifecycleErr
}

func (n *Notifier) deliverBatch(ctx context.Context, alerts []domainsystem.Alert) {
	if ctx.Err() != nil {
		for range alerts {
			n.observe("dropped", 0)
		}
		return
	}
	if n.controller != nil {
		alerts = n.controller.Collapse(alerts)
	}
	if len(alerts) == 0 {
		return
	}

	start := time.Now()
	message := buildMessage(n.subjectPrefix, n.from, n.to, alerts)
	err := n.sender.Send(ctx, message)
	if err != nil {
		n.observe("failed", time.Since(start))
		slog.Warn(
			"email alert delivery failed",
			"event", "DATABASE_ALERT_EMAIL_FAILED",
			"batch_size", len(alerts),
			"error", err,
		)
		return
	}

	n.observe("sent", time.Since(start))
	if n.controller != nil {
		n.controller.MarkDelivered(ctx, alerts)
	}
}

func (n *Notifier) observe(status string, dur time.Duration) {
	if n.metrics != nil {
		n.metrics.ObserveAlertEmail(status, dur)
	}
}

func (n *Notifier) enqueueLifecycle(action string, alert domainsystem.Alert) {
	switch n.lifecycleQueue.Enqueue(lifecycleEvent{action: action, alert: alert}) {
	case workqueue.Accepted:
		n.observe("enqueued", 0)
	case workqueue.Closed:
		n.observe("dropped", 0)
	case workqueue.Full:
		n.observe("dropped", 0)
		slog.Warn(
			"email lifecycle queue full; dropping notification",
			"event", "DATABASE_ALERT_EMAIL_DROPPED",
			"action", action,
			"alert_id", alert.ID,
			"alert_type", alert.AlertType,
		)
	}
}

func (n *Notifier) lifecycleWorker(ctx context.Context, events <-chan lifecycleEvent, _ <-chan struct{}) {
	for item := range events {
		if ctx.Err() != nil {
			n.observe("dropped", 0)
			continue
		}
		n.deliverLifecycle(ctx, item.action, item.alert)
	}
}

func (n *Notifier) deliverLifecycle(ctx context.Context, action string, alert domainsystem.Alert) {
	start := time.Now()
	rendered := alerttemplate.RenderLifecycle(action, alert)
	message := Message{
		From:    n.from,
		To:      append([]string(nil), n.to...),
		Subject: applyPrefix(n.subjectPrefix, rendered.Subject),
		Body:    strings.Join(append([]string{rendered.Headline}, rendered.Details...), "\n"),
	}
	if err := n.sender.Send(ctx, message); err != nil {
		n.observe("failed", time.Since(start))
		return
	}
	n.observe("sent", time.Since(start))
}

func (s *smtpSender) Send(ctx context.Context, message Message) error {
	address := fmt.Sprintf("%s:%d", s.host, s.port)
	dialer := &net.Dialer{Timeout: s.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	deadline, hasDeadline := ctx.Deadline()
	if s.timeout > 0 {
		timeoutAt := time.Now().Add(s.timeout)
		if !hasDeadline || timeoutAt.Before(deadline) {
			deadline = timeoutAt
		}
	}
	if !deadline.IsZero() {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, s.host)
	if err != nil {
		return err
	}
	defer client.Close()

	if s.startTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(s.tlsConfig); err != nil {
				return err
			}
		}
	}

	if s.username != "" {
		auth := smtp.PlainAuth("", s.username, s.password, s.host)
		if err := client.Auth(auth); err != nil {
			return err
		}
	}

	if err := client.Mail(message.From); err != nil {
		return err
	}
	for _, recipient := range message.To {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}

	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write([]byte(buildRFC822(message))); err != nil {
		_ = writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	return client.Quit()
}

func parseRecipients(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	})
	recipients := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	return recipients
}

func buildMessage(prefix string, from string, to []string, alerts []domainsystem.Alert) Message {
	if len(alerts) == 1 {
		rendered := alerttemplate.RenderSingle(alerts[0])
		return Message{
			From:    from,
			To:      to,
			Subject: applyPrefix(prefix, rendered.Subject),
			Body:    strings.Join(append([]string{rendered.Headline, ""}, rendered.Details...), "\n"),
		}
	}

	rendered := alerttemplate.RenderDigest(alerts)
	var body bytes.Buffer
	body.WriteString(rendered.Summary + "\n\n")
	body.WriteString(strings.Join(rendered.Lines, "\n"))
	return Message{
		From:    from,
		To:      to,
		Subject: applyPrefix(prefix, rendered.Subject),
		Body:    body.String(),
	}
}

func applyPrefix(prefix string, subject string) string {
	if strings.TrimSpace(prefix) == "" {
		return subject
	}
	return strings.TrimSpace(prefix) + " " + subject
}

func buildRFC822(message Message) string {
	from := message.From
	if addr, err := mail.ParseAddress(message.From); err == nil {
		from = addr.String()
	}

	var body bytes.Buffer
	body.WriteString("From: " + from + "\r\n")
	body.WriteString("To: " + strings.Join(message.To, ", ") + "\r\n")
	body.WriteString("Subject: " + message.Subject + "\r\n")
	body.WriteString("MIME-Version: 1.0\r\n")
	body.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	body.WriteString("\r\n")
	body.WriteString(message.Body)
	return body.String()
}
