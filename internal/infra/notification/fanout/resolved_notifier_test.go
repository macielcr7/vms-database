package fanout

import (
	"context"
	"testing"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type resolvedNotifierStub struct {
	count int
	last  domainsystem.Alert
}

func (s *resolvedNotifierStub) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	s.count++
	s.last = alert
}

func TestNewResolved_FiltersNilAndReturnsNilWhenEmpty(t *testing.T) {
	t.Parallel()

	if got := NewResolved(nil); got != nil {
		t.Fatalf("expected nil notifier")
	}
}

func TestResolvedNotifier_NotifyAlertResolved_Fanout(t *testing.T) {
	t.Parallel()

	first := &resolvedNotifierStub{}
	second := &resolvedNotifierStub{}
	var nilNotifier portnotification.ResolvedAlertNotifier
	notifier := NewResolved(first, nilNotifier, second)

	notifier.NotifyAlertResolved(context.Background(), domainsystem.Alert{ID: 7, Resolved: true})
	if first.count != 1 || second.count != 1 || !first.last.Resolved || !second.last.Resolved {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
}
