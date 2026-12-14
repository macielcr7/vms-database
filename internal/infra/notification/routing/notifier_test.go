package routing

import (
	"context"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type notifierSpy struct {
	count       int
	escalations int
}

func (n *notifierSpy) NotifyAlertOpened(context.Context, domainsystem.Alert) {
	n.count++
}

func (n *notifierSpy) NotifyAlertEscalated(context.Context, domainsystem.Alert) {
	n.escalations++
}

type maintenanceCalendar []CalendarWindow

func (c maintenanceCalendar) CalendarWindows(context.Context, string) []CalendarWindow {
	return c
}

func TestEscalationHonorsRoutingAndAcknowledgment(t *testing.T) {
	now := time.Now().UTC()
	calendar := maintenanceCalendar{{Start: now.Add(-time.Hour), End: now.Add(time.Hour)}}
	for _, tc := range []struct {
		name         string
		policy       Policy
		acknowledged bool
		want         int
	}{
		{"high-only webhook", Policy{Channel: "webhook", MinSeverity: domainsystem.AlertSeverityHigh}, false, 1},
		{"acknowledged webhook", Policy{Channel: "webhook"}, true, 1},
		{"critical-only webhook", Policy{Channel: "webhook", MinSeverity: domainsystem.AlertSeverityCritical}, false, 0},
		{"no acknowledged page", Policy{Channel: "pagerduty"}, true, 0},
		{"no acknowledged slack", Policy{Channel: "slack"}, true, 0},
		{"no acknowledged email", Policy{Channel: "email"}, true, 0},
		{"no dynamic maintenance bypass", Policy{Channel: "slack", DynamicCalendarProvider: calendar}, false, 0},
		{"explicit bypass", Policy{Channel: "email", DynamicCalendarProvider: calendar, MaintenanceBypassSeverity: domainsystem.AlertSeverityHigh}, false, 1},
		{"type override", Policy{Channel: "slack", TypeMinSeverity: map[string]domainsystem.AlertSeverity{domainsystem.VideoDegraded: domainsystem.AlertSeverityCritical}}, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inner := &notifierSpy{}
			n := newWithNow(inner, tc.policy, func() time.Time { return now })
			n.NotifyAlertEscalated(t.Context(), domainsystem.Alert{ID: 51, AlertType: domainsystem.VideoDegraded, Severity: domainsystem.AlertSeverityHigh, Acknowledged: tc.acknowledged})
			if inner.count != 0 || inner.escalations != tc.want {
				t.Fatalf("opened=%d escalated=%d want=%d", inner.count, inner.escalations, tc.want)
			}
		})
	}
}

type stateRepoSpy struct {
	state domainsystem.AlertNotificationState
	found bool
	err   error
}

func (r *stateRepoSpy) FindNotificationState(context.Context, uint64, string) (domainsystem.AlertNotificationState, bool, error) {
	return r.state, r.found, r.err
}

func (r *stateRepoSpy) UpsertNotificationState(context.Context, domainsystem.AlertNotificationStateUpsertParams) (domainsystem.AlertNotificationState, error) {
	return domainsystem.AlertNotificationState{}, nil
}

func (r *stateRepoSpy) SetNotificationStateRemoteResource(context.Context, domainsystem.AlertNotificationStateRemoteResourceParams) (domainsystem.AlertNotificationState, bool, error) {
	return domainsystem.AlertNotificationState{}, false, nil
}

func TestNotifier_FiltersBelowMinSeverity(t *testing.T) {
	inner := &notifierSpy{}
	notifier := New(inner, Policy{
		Channel:     "slack",
		MinSeverity: domainsystem.AlertSeverityHigh,
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		Severity: domainsystem.AlertSeverityMedium,
	})

	if inner.count != 0 {
		t.Fatalf("count=%d want 0", inner.count)
	}
}

func TestNotifier_ForwardsWhenSeverityMatchesThreshold(t *testing.T) {
	inner := &notifierSpy{}
	notifier := New(inner, Policy{
		Channel:     "email",
		MinSeverity: domainsystem.AlertSeverityCritical,
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		Severity: domainsystem.AlertSeverityCritical,
	})

	if inner.count != 1 {
		t.Fatalf("count=%d want 1", inner.count)
	}
}

func TestNotifier_DefaultsInvalidThresholdToLow(t *testing.T) {
	inner := &notifierSpy{}
	notifier := New(inner, Policy{
		Channel:     "webhook",
		MinSeverity: domainsystem.AlertSeverity("invalid"),
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		Severity: domainsystem.AlertSeverityLow,
	})

	if inner.count != 1 {
		t.Fatalf("count=%d want 1", inner.count)
	}
}

func TestNotifier_UsesAlertTypeSeverityOverride(t *testing.T) {
	inner := &notifierSpy{}
	notifier := New(inner, Policy{
		Channel:     "email",
		MinSeverity: domainsystem.AlertSeverityCritical,
		TypeMinSeverity: map[string]domainsystem.AlertSeverity{
			"DVR_OFFLINE": domainsystem.AlertSeverityHigh,
		},
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 1 {
		t.Fatalf("count=%d want 1", inner.count)
	}
}

func TestNotifier_SuppressesInsideMaintenanceWindow(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:               "slack",
		MinSeverity:           domainsystem.AlertSeverityHigh,
		MaintenanceWindow:     &Window{StartMinute: 22 * 60, EndMinute: 7 * 60},
		MaintenanceAlertTypes: map[string]struct{}{"CONVERSION_FAILED": {}},
	}, func() time.Time {
		return time.Date(2026, 3, 9, 23, 30, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		AlertType: "CONVERSION_FAILED",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 0 {
		t.Fatalf("count=%d want 0", inner.count)
	}
}

func TestNotifier_AllowsBypassSeverityDuringMaintenance(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:                   "email",
		MinSeverity:               domainsystem.AlertSeverityHigh,
		MaintenanceWindow:         &Window{StartMinute: 1 * 60, EndMinute: 5 * 60},
		MaintenanceBypassSeverity: domainsystem.AlertSeverityCritical,
	}, func() time.Time {
		return time.Date(2026, 3, 9, 2, 0, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityCritical,
	})

	if inner.count != 1 {
		t.Fatalf("count=%d want 1", inner.count)
	}
}

func TestNotifier_IgnoresMaintenanceForOtherAlertTypes(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:               "slack",
		MinSeverity:           domainsystem.AlertSeverityHigh,
		MaintenanceWindow:     &Window{StartMinute: 22 * 60, EndMinute: 7 * 60},
		MaintenanceAlertTypes: map[string]struct{}{"CONVERSION_FAILED": {}},
	}, func() time.Time {
		return time.Date(2026, 3, 9, 23, 30, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 1 {
		t.Fatalf("count=%d want 1", inner.count)
	}
}

func TestNotifier_SuppressesInsideWeeklyMaintenanceSchedule(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:     "slack",
		MinSeverity: domainsystem.AlertSeverityHigh,
		MaintenanceSchedule: []WeeklyWindow{
			{
				Days:        map[time.Weekday]struct{}{time.Monday: {}},
				StartMinute: 22 * 60,
				EndMinute:   7 * 60,
			},
		},
	}, func() time.Time {
		return time.Date(2026, 3, 9, 23, 0, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 0 {
		t.Fatalf("count=%d want 0", inner.count)
	}
}

func TestNotifier_SuppressesInsideCalendarMaintenanceWindow(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:     "email",
		MinSeverity: domainsystem.AlertSeverityHigh,
		MaintenanceCalendar: []CalendarWindow{
			{
				Start: time.Date(2026, 12, 24, 18, 0, 0, 0, time.UTC),
				End:   time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC),
			},
		},
	}, func() time.Time {
		return time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 0 {
		t.Fatalf("count=%d want 0", inner.count)
	}
}

func TestNotifier_AllowsEscalationFromPreviousChannel(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:                    "email",
		MinSeverity:                domainsystem.AlertSeverityCritical,
		EscalationStateStore:       &stateRepoSpy{found: true, state: domainsystem.AlertNotificationState{NotificationCount: 3}},
		EscalateFromChannel:        "slack",
		EscalateAfterNotifications: 3,
		EscalationAlertTypes:       map[string]struct{}{"DVR_OFFLINE": {}},
	}, func() time.Time {
		return time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        10,
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 1 {
		t.Fatalf("count=%d want 1", inner.count)
	}
}

func TestNotifier_DoesNotEscalateBeforeThreshold(t *testing.T) {
	inner := &notifierSpy{}
	notifier := newWithNow(inner, Policy{
		Channel:                    "email",
		MinSeverity:                domainsystem.AlertSeverityCritical,
		EscalationStateStore:       &stateRepoSpy{found: true, state: domainsystem.AlertNotificationState{NotificationCount: 2}},
		EscalateFromChannel:        "slack",
		EscalateAfterNotifications: 3,
	}, func() time.Time {
		return time.Date(2026, 3, 9, 12, 0, 0, 0, time.UTC)
	})

	notifier.NotifyAlertOpened(context.Background(), domainsystem.Alert{
		ID:        10,
		AlertType: "DVR_OFFLINE",
		Severity:  domainsystem.AlertSeverityHigh,
	})

	if inner.count != 0 {
		t.Fatalf("count=%d want 0", inner.count)
	}
}
