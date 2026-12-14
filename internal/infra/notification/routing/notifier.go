package routing

import (
	"context"
	"strings"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type Window struct {
	StartMinute int
	EndMinute   int
}

type WeeklyWindow struct {
	Days        map[time.Weekday]struct{}
	StartMinute int
	EndMinute   int
}

type CalendarWindow struct {
	Start time.Time
	End   time.Time
}

type Policy struct {
	Channel                    string
	MinSeverity                domainsystem.AlertSeverity
	TypeMinSeverity            map[string]domainsystem.AlertSeverity
	MaintenanceWindow          *Window
	MaintenanceSchedule        []WeeklyWindow
	MaintenanceCalendar        []CalendarWindow
	DynamicCalendarProvider    DynamicCalendarProvider
	MaintenanceAlertTypes      map[string]struct{}
	MaintenanceBypassSeverity  domainsystem.AlertSeverity
	EscalationStateStore       portssystem.AlertNotificationStateRepository
	EscalateFromChannel        string
	EscalateAfterNotifications int
	EscalationAlertTypes       map[string]struct{}
}

type Notifier struct {
	inner                      portnotification.AlertNotifier
	channel                    string
	minSeverity                domainsystem.AlertSeverity
	typeMinSeverity            map[string]domainsystem.AlertSeverity
	maintenanceWindow          *Window
	maintenanceSchedule        []WeeklyWindow
	maintenanceCalendar        []CalendarWindow
	dynamicCalendarProvider    DynamicCalendarProvider
	maintenanceAlertTypes      map[string]struct{}
	maintenanceBypassSeverity  domainsystem.AlertSeverity
	escalationStateStore       portssystem.AlertNotificationStateRepository
	escalateFromChannel        string
	escalateAfterNotifications int
	escalationAlertTypes       map[string]struct{}
	now                        func() time.Time
}

func New(inner portnotification.AlertNotifier, policy Policy) *Notifier {
	return newWithNow(inner, policy, time.Now)
}

func newWithNow(inner portnotification.AlertNotifier, policy Policy, now func() time.Time) *Notifier {
	if inner == nil {
		return nil
	}

	minSeverity := policy.MinSeverity
	if !minSeverity.IsValid() {
		minSeverity = domainsystem.AlertSeverityLow
	}
	maintenanceBypassSeverity := policy.MaintenanceBypassSeverity
	if !maintenanceBypassSeverity.IsValid() {
		maintenanceBypassSeverity = domainsystem.AlertSeverityCritical
	}
	if now == nil {
		now = time.Now
	}

	return &Notifier{
		inner:                      inner,
		channel:                    strings.TrimSpace(policy.Channel),
		minSeverity:                minSeverity,
		typeMinSeverity:            cloneSeverityMap(policy.TypeMinSeverity),
		maintenanceWindow:          normalizeWindow(policy.MaintenanceWindow),
		maintenanceSchedule:        normalizeWeeklyWindows(policy.MaintenanceSchedule),
		maintenanceCalendar:        normalizeCalendarWindows(policy.MaintenanceCalendar),
		dynamicCalendarProvider:    policy.DynamicCalendarProvider,
		maintenanceAlertTypes:      cloneStringSet(policy.MaintenanceAlertTypes),
		maintenanceBypassSeverity:  maintenanceBypassSeverity,
		escalationStateStore:       policy.EscalationStateStore,
		escalateFromChannel:        strings.TrimSpace(strings.ToLower(policy.EscalateFromChannel)),
		escalateAfterNotifications: policy.EscalateAfterNotifications,
		escalationAlertTypes:       cloneStringSet(policy.EscalationAlertTypes),
		now:                        now,
	}
}

func (n *Notifier) NotifyAlertOpened(ctx context.Context, alert domainsystem.Alert) {
	if n.allows(ctx, alert) {
		n.inner.NotifyAlertOpened(ctx, alert)
	}
}

func (n *Notifier) NotifyAlertEscalated(ctx context.Context, alert domainsystem.Alert) {
	// Keep lifecycle subscribers informed without paging an operator again.
	if n == nil || alert.Resolved || (alert.Acknowledged && n.channel != "webhook") {
		return
	}
	if target, ok := n.inner.(portnotification.EscalatedAlertNotifier); ok && n.allows(ctx, alert) {
		target.NotifyAlertEscalated(ctx, alert)
	}
}

func (n *Notifier) allows(ctx context.Context, alert domainsystem.Alert) bool {
	if n == nil || n.inner == nil || !alert.Severity.IsValid() {
		return false
	}
	return (!alert.Severity.LessThan(n.effectiveMinSeverity(alert.AlertType)) || n.isEscalated(ctx, alert)) &&
		!n.isSuppressedByMaintenance(ctx, alert)
}

func (n *Notifier) effectiveMinSeverity(alertType string) domainsystem.AlertSeverity {
	if n == nil {
		return domainsystem.AlertSeverityLow
	}
	override, ok := n.typeMinSeverity[strings.ToUpper(strings.TrimSpace(alertType))]
	if ok && override.IsValid() {
		return override
	}
	return n.minSeverity
}

func (n *Notifier) isSuppressedByMaintenance(ctx context.Context, alert domainsystem.Alert) bool {
	if n == nil || (n.maintenanceWindow == nil && len(n.maintenanceSchedule) == 0 && len(n.maintenanceCalendar) == 0 && n.dynamicCalendarProvider == nil) {
		return false
	}
	if alert.Severity.IsValid() && !alert.Severity.LessThan(n.maintenanceBypassSeverity) {
		return false
	}
	if len(n.maintenanceAlertTypes) > 0 {
		if _, ok := n.maintenanceAlertTypes[strings.ToUpper(strings.TrimSpace(alert.AlertType))]; !ok {
			return false
		}
	}
	now := n.now().UTC()
	if n.maintenanceWindow != nil && n.maintenanceWindow.Contains(now) {
		return true
	}
	for _, window := range n.maintenanceSchedule {
		if window.Contains(now) {
			return true
		}
	}
	for _, window := range n.maintenanceCalendar {
		if window.Contains(now) {
			return true
		}
	}
	if n.dynamicCalendarProvider != nil {
		for _, window := range n.dynamicCalendarProvider.CalendarWindows(ctx, n.channel) {
			if window.Contains(now) {
				return true
			}
		}
	}
	return false
}

func (n *Notifier) isEscalated(ctx context.Context, alert domainsystem.Alert) bool {
	if n == nil || n.escalationStateStore == nil || n.escalateFromChannel == "" || n.escalateAfterNotifications <= 0 {
		return false
	}
	if len(n.escalationAlertTypes) > 0 {
		if _, ok := n.escalationAlertTypes[strings.ToUpper(strings.TrimSpace(alert.AlertType))]; !ok {
			return false
		}
	}
	state, found, err := n.escalationStateStore.FindNotificationState(ctx, alert.ID, n.escalateFromChannel)
	if err != nil || !found {
		return false
	}
	return state.NotificationCount >= uint64(n.escalateAfterNotifications)
}

func (w *Window) Contains(now time.Time) bool {
	if w == nil {
		return false
	}
	minute := now.UTC().Hour()*60 + now.UTC().Minute()
	if w.StartMinute < w.EndMinute {
		return minute >= w.StartMinute && minute < w.EndMinute
	}
	return minute >= w.StartMinute || minute < w.EndMinute
}

func (w WeeklyWindow) Contains(now time.Time) bool {
	if len(w.Days) == 0 {
		return false
	}
	if _, ok := w.Days[now.UTC().Weekday()]; !ok {
		return false
	}
	minute := now.UTC().Hour()*60 + now.UTC().Minute()
	if w.StartMinute < w.EndMinute {
		return minute >= w.StartMinute && minute < w.EndMinute
	}
	return minute >= w.StartMinute || minute < w.EndMinute
}

func (w CalendarWindow) Contains(now time.Time) bool {
	utcNow := now.UTC()
	return (utcNow.Equal(w.Start) || utcNow.After(w.Start)) && utcNow.Before(w.End)
}

func normalizeWindow(window *Window) *Window {
	if window == nil {
		return nil
	}
	if window.StartMinute < 0 || window.StartMinute >= 24*60 || window.EndMinute < 0 || window.EndMinute >= 24*60 || window.StartMinute == window.EndMinute {
		return nil
	}
	return &Window{StartMinute: window.StartMinute, EndMinute: window.EndMinute}
}

func cloneSeverityMap(items map[string]domainsystem.AlertSeverity) map[string]domainsystem.AlertSeverity {
	if len(items) == 0 {
		return nil
	}
	cloned := make(map[string]domainsystem.AlertSeverity, len(items))
	for key, value := range items {
		cloned[strings.ToUpper(strings.TrimSpace(key))] = value
	}
	return cloned
}

func cloneStringSet(items map[string]struct{}) map[string]struct{} {
	if len(items) == 0 {
		return nil
	}
	cloned := make(map[string]struct{}, len(items))
	for key := range items {
		cloned[strings.ToUpper(strings.TrimSpace(key))] = struct{}{}
	}
	return cloned
}

func normalizeWeeklyWindows(items []WeeklyWindow) []WeeklyWindow {
	if len(items) == 0 {
		return nil
	}
	normalized := make([]WeeklyWindow, 0, len(items))
	for _, item := range items {
		if item.StartMinute < 0 || item.StartMinute >= 24*60 || item.EndMinute < 0 || item.EndMinute >= 24*60 || item.StartMinute == item.EndMinute || len(item.Days) == 0 {
			continue
		}
		days := make(map[time.Weekday]struct{}, len(item.Days))
		for day := range item.Days {
			days[day] = struct{}{}
		}
		normalized = append(normalized, WeeklyWindow{
			Days:        days,
			StartMinute: item.StartMinute,
			EndMinute:   item.EndMinute,
		})
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func normalizeCalendarWindows(items []CalendarWindow) []CalendarWindow {
	if len(items) == 0 {
		return nil
	}
	normalized := make([]CalendarWindow, 0, len(items))
	for _, item := range items {
		start := item.Start.UTC()
		end := item.End.UTC()
		if !end.After(start) {
			continue
		}
		normalized = append(normalized, CalendarWindow{
			Start: start,
			End:   end,
		})
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}
