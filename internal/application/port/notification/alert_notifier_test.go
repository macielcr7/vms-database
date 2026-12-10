package notification

import (
	"context"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type fakeAlertNotifier struct {
	alert domainsystem.Alert
}

func (f *fakeAlertNotifier) NotifyAlertOpened(_ context.Context, alert domainsystem.Alert) {
	f.alert = alert
}

func TestAlertNotifierContract(t *testing.T) {
	t.Parallel()

	notifier := &fakeAlertNotifier{}
	want := domainsystem.Alert{ID: 7, AlertType: "DVR_OFFLINE"}

	notifier.NotifyAlertOpened(context.Background(), want)
	if notifier.alert.ID != want.ID || notifier.alert.AlertType != want.AlertType {
		t.Fatalf("alert=%+v", notifier.alert)
	}
}

var _ AlertNotifier = (*fakeAlertNotifier)(nil)
