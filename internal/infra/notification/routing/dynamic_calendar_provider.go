package routing

import (
	"context"
	"strings"
	"sync"
	"time"

	svcconfig "github.com/macielcr7/vms-database/internal/config"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

const (
	alertSlackMaintenanceCalendarKey = "alerts.slack.maintenance_calendar_utc"
	alertEmailMaintenanceCalendarKey = "alerts.email.maintenance_calendar_utc"
)

type DynamicCalendarProvider interface {
	CalendarWindows(ctx context.Context, channel string) []CalendarWindow
}

type SystemConfigDynamicCalendarProvider struct {
	repo portssystem.SystemConfigRepository
	ttl  time.Duration
	now  func() time.Time

	mu    sync.RWMutex
	cache map[string]calendarCacheEntry
}

type calendarCacheEntry struct {
	loadedAt time.Time
	windows  []CalendarWindow
}

func NewSystemConfigDynamicCalendarProvider(repo portssystem.SystemConfigRepository, ttl time.Duration) *SystemConfigDynamicCalendarProvider {
	return &SystemConfigDynamicCalendarProvider{
		repo:  repo,
		ttl:   ttl,
		now:   time.Now,
		cache: map[string]calendarCacheEntry{},
	}
}

func (p *SystemConfigDynamicCalendarProvider) CalendarWindows(ctx context.Context, channel string) []CalendarWindow {
	if p == nil || p.repo == nil {
		return nil
	}
	key, ok := calendarKeyForChannel(channel)
	if !ok {
		return nil
	}

	now := p.now().UTC()
	if cached, ok := p.getCached(key, now); ok {
		return cached
	}

	value, err := p.repo.GetValueByKey(ctx, key)
	if err != nil {
		if cached, ok := p.getAnyCached(key); ok {
			return cached
		}
		if err == portscommon.ErrNotFound {
			return nil
		}
		return nil
	}

	windows, err := svcconfig.ParseCalendarWindowsValue(value)
	if err != nil {
		return nil
	}

	converted := make([]CalendarWindow, 0, len(windows))
	for _, item := range windows {
		converted = append(converted, CalendarWindow{
			Start: item.Start.UTC(),
			End:   item.End.UTC(),
		})
	}

	p.mu.Lock()
	p.cache[key] = calendarCacheEntry{loadedAt: now, windows: cloneCalendarWindows(converted)}
	p.mu.Unlock()

	return converted
}

func (p *SystemConfigDynamicCalendarProvider) getCached(key string, now time.Time) ([]CalendarWindow, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	entry, ok := p.cache[key]
	if !ok {
		return nil, false
	}
	if p.ttl > 0 && now.Sub(entry.loadedAt) > p.ttl {
		return nil, false
	}
	return cloneCalendarWindows(entry.windows), true
}

func (p *SystemConfigDynamicCalendarProvider) getAnyCached(key string) ([]CalendarWindow, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	entry, ok := p.cache[key]
	if !ok {
		return nil, false
	}
	return cloneCalendarWindows(entry.windows), true
}

func calendarKeyForChannel(channel string) (string, bool) {
	switch strings.TrimSpace(strings.ToLower(channel)) {
	case "slack":
		return alertSlackMaintenanceCalendarKey, true
	case "email":
		return alertEmailMaintenanceCalendarKey, true
	default:
		return "", false
	}
}

func cloneCalendarWindows(items []CalendarWindow) []CalendarWindow {
	if len(items) == 0 {
		return nil
	}
	out := make([]CalendarWindow, len(items))
	copy(out, items)
	return out
}
