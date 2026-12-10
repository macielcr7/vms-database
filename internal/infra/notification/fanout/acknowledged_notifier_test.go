package fanout

import (
	"context"
	"testing"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type acknowledgedNotifierStub struct {
	count int
	last  domainsystem.Alert
}

func (s *acknowledgedNotifierStub) NotifyAlertAcknowledged(_ context.Context, alert domainsystem.Alert) {
	s.count++
	s.last = alert
}

func TestNewAcknowledged_FiltersNilAndReturnsNilWhenEmpty(t *testing.T) {
	t.Parallel()

	if got := NewAcknowledged(nil); got != nil {
		t.Fatalf("expected nil notifier")
	}
}

func TestAcknowledgedNotifier_NotifyAlertAcknowledged_Fanout(t *testing.T) {
	t.Parallel()

	first := &acknowledgedNotifierStub{}
	second := &acknowledgedNotifierStub{}
	var nilNotifier portnotification.AcknowledgedAlertNotifier
	notifier := NewAcknowledged(first, nilNotifier, second)

	notifier.NotifyAlertAcknowledged(context.Background(), domainsystem.Alert{ID: 7, Acknowledged: true})
	if first.count != 1 || second.count != 1 || !first.last.Acknowledged || !second.last.Acknowledged {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
}
