package fanout

import (
	"context"
	"testing"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type alertNotifierStub struct {
	count int
	last  domainsystem.Alert
}

func (s *alertNotifierStub) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	s.count++
	s.last = alert
}

type escalationStub struct {
	alertNotifierStub
	escalations int
}

func (s *escalationStub) NotifyAlertEscalated(_ context.Context, alert domainsystem.Alert) {
	s.escalations++
	s.last = alert
}

func TestEscalationSkipsOpeningOnlySubscribers(t *testing.T) {
	legacy, current := &alertNotifierStub{}, &escalationStub{}
	n := New(legacy, current)
	n.NotifyAlertEscalated(t.Context(), domainsystem.Alert{ID: 17})
	if legacy.count != 0 || current.count != 0 || current.escalations != 1 || current.last.ID != 17 {
		t.Fatalf("legacy=%+v current=%+v", legacy, current)
	}
}

func TestNew_FiltersNilAndReturnsNilWhenEmpty(t *testing.T) {
	t.Parallel()

	if got := New(nil); got != nil {
		t.Fatalf("expected nil notifier")
	}
}

func TestNotifier_NotifyAlertOpened_Fanout(t *testing.T) {
	t.Parallel()

	first := &alertNotifierStub{}
	second := &alertNotifierStub{}
	var nilNotifier portnotification.AlertNotifier
	notifier := New(first, nilNotifier, second)

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{ID: 7})
	if first.count != 1 || second.count != 1 || first.last.ID != 7 || second.last.ID != 7 {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
}
