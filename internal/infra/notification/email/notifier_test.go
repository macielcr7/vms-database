package email

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type observerSpy struct {
	mu     sync.Mutex
	status []string
}

func (o *observerSpy) ObserveAlertEmail(status string, _ time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.status = append(o.status, status)
}

type senderSpy struct {
	mu       sync.Mutex
	messages []Message
	block    <-chan struct{}
	err      error
}

func (s *senderSpy) Send(_ context.Context, message Message) error {
	if s.block != nil {
		<-s.block
	}
	if s.err != nil {
		return s.err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = append(s.messages, message)
	return nil
}

func TestNotifier_DeliversEmailMessage(t *testing.T) {
	sender := &senderSpy{}
	observer := &observerSpy{}
	notifier := newWithSender(Config{
		From:          "alerts@example.com",
		SubjectPrefix: "[VMS]",
	}, []string{"ops@example.com"}, sender, observer, 1, time.Millisecond, 10)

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

	sender.mu.Lock()
	defer sender.mu.Unlock()
	if len(sender.messages) != 1 {
		t.Fatalf("messages=%d want 1", len(sender.messages))
	}
	msg := sender.messages[0]
	if msg.From != "alerts@example.com" {
		t.Fatalf("from=%q", msg.From)
	}
	if len(msg.To) != 1 || msg.To[0] != "ops@example.com" {
		t.Fatalf("to=%v", msg.To)
	}
	if !strings.Contains(msg.Subject, "[VMS]") {
		t.Fatalf("subject=%q", msg.Subject)
	}
	if !strings.Contains(msg.Body, "Conversion failed") {
		t.Fatalf("body=%q", msg.Body)
	}
}

func TestNotifier_DeliversAcknowledgedLifecycleEmailWhenEnabled(t *testing.T) {
	sender := &senderSpy{}
	observer := &observerSpy{}
	notifier := newWithSender(Config{
		From:               "alerts@example.com",
		SubjectPrefix:      "[VMS]",
		NotifyAcknowledged: true,
	}, []string{"ops@example.com"}, sender, observer, 1, time.Hour, 10)

	ackAt := time.Date(2026, time.March, 10, 16, 30, 0, 0, time.UTC)
	userID := uint64(99)
	notifier.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{
		ID:             12,
		AlertType:      "CONVERSION_FAILED",
		Severity:       domainsystem.AlertSeverityHigh,
		Title:          "Conversion failed",
		Message:        "investigating",
		Source:         "vms-convert",
		Acknowledged:   true,
		AcknowledgedAt: &ackAt,
		AcknowledgedBy: &userID,
	})

	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	sender.mu.Lock()
	defer sender.mu.Unlock()
	if len(sender.messages) != 1 {
		t.Fatalf("messages=%d want 1", len(sender.messages))
	}
	if !strings.Contains(sender.messages[0].Subject, "Reconhecido") {
		t.Fatalf("subject=%q", sender.messages[0].Subject)
	}
}

func TestNotifier_DropsWhenQueueFull(t *testing.T) {
	block := make(chan struct{})
	observer := &observerSpy{}
	notifier := newWithSender(Config{
		From: "alerts@example.com",
	}, []string{"ops@example.com"}, &senderSpy{block: block}, observer, 1, time.Hour, 10)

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

func TestNotifier_RecordsFailure(t *testing.T) {
	observer := &observerSpy{}
	notifier := newWithSender(Config{
		From: "alerts@example.com",
	}, []string{"ops@example.com"}, &senderSpy{err: errors.New("smtp down")}, observer, 1, time.Millisecond, 10)

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        9,
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
		Title:     "DVR offline",
		Message:   "dial timeout",
		Source:    "vms-engine",
	})
	if err := notifier.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	foundFailed := false
	for _, status := range observer.status {
		if status == "failed" {
			foundFailed = true
			break
		}
	}
	if !foundFailed {
		t.Fatalf("expected failed metric, got %v", observer.status)
	}
}

func TestNotifier_ShutdownCancelsSMTPDigestAndLifecycle(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	started := make(chan struct{}, 2)
	canceled := make(chan error, 2)
	for range 2 {
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			// The client waits for the SMTP greeting until shutdown closes its socket.
			started <- struct{}{}
			_, err = conn.Read(make([]byte, 1))
			canceled <- err
		}()
	}

	observer := &observerSpy{}
	port := listener.Addr().(*net.TCPAddr).Port
	notifier, err := New(Config{
		Enabled: true, SMTPHost: "127.0.0.1", SMTPPort: port,
		From: "alerts@example.test", To: "ops@example.test", Timeout: time.Minute,
		DigestMaxItems: 1, QueueSize: 1, NotifyResolved: true,
	}, observer)
	if err != nil {
		t.Fatal(err)
	}
	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{ID: 1})
	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 1})
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("SMTP connection did not start")
		}
	}
	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{ID: 2})
	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 2})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := notifier.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown() error = %v, want deadline exceeded", err)
	}
	for range 2 {
		select {
		case err := <-canceled:
			if !errors.Is(err, io.EOF) {
				t.Fatalf("SMTP socket read = %v, want EOF", err)
			}
		case <-time.After(time.Second):
			t.Fatal("SMTP connection was not canceled")
		}
	}
	waitCtx, waitCancel := context.WithTimeout(context.Background(), time.Second)
	defer waitCancel()
	if err := notifier.Shutdown(waitCtx); err != nil {
		t.Fatalf("waiting for shutdown: %v", err)
	}

	observer.mu.Lock()
	defer observer.mu.Unlock()
	var dropped int
	for _, status := range observer.status {
		if status == "dropped" {
			dropped++
		}
	}
	if dropped != 2 || slices.Contains(observer.status, "sent") {
		t.Fatalf("statuses = %v, want 2 drops and no deliveries", observer.status)
	}
}
