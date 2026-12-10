package routing

import (
	"context"
	"errors"
	"testing"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type dynamicCalendarRepoSpy struct {
	values map[string]string
	err    error
	calls  int
}

func (s *dynamicCalendarRepoSpy) GetValueByKey(_ context.Context, key string) (string, error) {
	s.calls++
	if s.err != nil {
		return "", s.err
	}
	value, ok := s.values[key]
	if !ok {
		return "", portscommon.ErrNotFound
	}
	return value, nil
}

func (s *dynamicCalendarRepoSpy) SetValueByKey(context.Context, string, string) error {
	return nil
}

func TestSystemConfigDynamicCalendarProvider_CachesValue(t *testing.T) {
	repo := &dynamicCalendarRepoSpy{values: map[string]string{
		alertSlackMaintenanceCalendarKey: "2026-12-25",
	}}
	provider := NewSystemConfigDynamicCalendarProvider(repo, time.Minute)
	provider.now = func() time.Time {
		return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	}

	first := provider.CalendarWindows(context.Background(), "slack")
	second := provider.CalendarWindows(context.Background(), "slack")

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("unexpected windows: first=%v second=%v", first, second)
	}
	if repo.calls != 1 {
		t.Fatalf("calls=%d want 1", repo.calls)
	}
}

func TestSystemConfigDynamicCalendarProvider_FailsOpenOnInvalidValue(t *testing.T) {
	repo := &dynamicCalendarRepoSpy{values: map[string]string{
		alertEmailMaintenanceCalendarKey: "2026-12-26T10:00Z..2026-12-24T10:00Z",
	}}
	provider := NewSystemConfigDynamicCalendarProvider(repo, time.Minute)

	windows := provider.CalendarWindows(context.Background(), "email")
	if len(windows) != 0 {
		t.Fatalf("windows=%v want empty", windows)
	}
}

func TestSystemConfigDynamicCalendarProvider_UsesStaleCacheOnFetchError(t *testing.T) {
	repo := &dynamicCalendarRepoSpy{values: map[string]string{
		alertSlackMaintenanceCalendarKey: "2026-12-25",
	}}
	provider := NewSystemConfigDynamicCalendarProvider(repo, time.Second)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	provider.now = func() time.Time { return now }

	if len(provider.CalendarWindows(context.Background(), "slack")) != 1 {
		t.Fatal("expected cached window")
	}

	now = now.Add(2 * time.Second)
	repo.err = errors.New("db down")
	windows := provider.CalendarWindows(context.Background(), "slack")
	if len(windows) != 1 {
		t.Fatalf("windows=%v want stale cache", windows)
	}
}
