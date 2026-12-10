package notification

import (
	"context"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type fakeResolvedAlertNotifier struct {
	alert domainsystem.Alert
}

func (f *fakeResolvedAlertNotifier) NotifyAlertResolved(_ context.Context, alert domainsystem.Alert) {
	f.alert = alert
}

func TestResolvedAlertNotifierContract(t *testing.T) {
	t.Parallel()

	notifier := &fakeResolvedAlertNotifier{}
	want := domainsystem.Alert{ID: 11, Resolved: true}

	notifier.NotifyAlertResolved(context.Background(), want)
	if notifier.alert.ID != want.ID || !notifier.alert.Resolved {
		t.Fatalf("alert=%+v", notifier.alert)
	}
}

var _ ResolvedAlertNotifier = (*fakeResolvedAlertNotifier)(nil)
