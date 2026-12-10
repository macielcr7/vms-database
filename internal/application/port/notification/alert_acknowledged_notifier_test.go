package notification

import (
	"context"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type fakeAcknowledgedAlertNotifier struct {
	alert domainsystem.Alert
}

func (f *fakeAcknowledgedAlertNotifier) NotifyAlertAcknowledged(_ context.Context, alert domainsystem.Alert) {
	f.alert = alert
}

func TestAcknowledgedAlertNotifierContract(t *testing.T) {
	t.Parallel()

	notifier := &fakeAcknowledgedAlertNotifier{}
	want := domainsystem.Alert{ID: 9, Acknowledged: true}

	notifier.NotifyAlertAcknowledged(context.Background(), want)
	if notifier.alert.ID != want.ID || !notifier.alert.Acknowledged {
		t.Fatalf("alert=%+v", notifier.alert)
	}
}

var _ AcknowledgedAlertNotifier = (*fakeAcknowledgedAlertNotifier)(nil)
