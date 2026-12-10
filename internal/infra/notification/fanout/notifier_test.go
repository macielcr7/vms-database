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
