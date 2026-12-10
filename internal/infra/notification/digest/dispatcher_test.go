package digest

import (
	"context"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

func TestDispatcher_FlushesByMaxItems(t *testing.T) {
	done := make(chan []domainsystem.Alert, 1)
	dispatcher := New(10, time.Minute, 2, func(alerts []domainsystem.Alert) {
		done <- alerts
	})

	if !dispatcher.Enqueue(domainsystem.Alert{ID: 1}) {
		t.Fatalf("enqueue 1 failed")
	}
	if !dispatcher.Enqueue(domainsystem.Alert{ID: 2}) {
		t.Fatalf("enqueue 2 failed")
	}

	select {
	case alerts := <-done:
		if len(alerts) != 2 {
			t.Fatalf("len=%d want 2", len(alerts))
		}
	case <-time.After(time.Second):
		t.Fatalf("timeout waiting flush")
	}
}

func TestDispatcher_FlushesOnShutdown(t *testing.T) {
	done := make(chan []domainsystem.Alert, 1)
	dispatcher := New(10, time.Minute, 10, func(alerts []domainsystem.Alert) {
		done <- alerts
	})

	if !dispatcher.Enqueue(domainsystem.Alert{ID: 1}) {
		t.Fatalf("enqueue failed")
	}
	if err := dispatcher.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}

	select {
	case alerts := <-done:
		if len(alerts) != 1 {
			t.Fatalf("len=%d want 1", len(alerts))
		}
	case <-time.After(time.Second):
		t.Fatalf("timeout waiting shutdown flush")
	}
}

func TestDispatcher_DropsWhenQueueFull(t *testing.T) {
	block := make(chan struct{})
	dispatcher := New(1, time.Minute, 1, func([]domainsystem.Alert) {
		<-block
	})
	if !dispatcher.Enqueue(domainsystem.Alert{ID: 1}) {
		t.Fatalf("enqueue 1 failed")
	}
	if dispatcher.Enqueue(domainsystem.Alert{ID: 2}) {
		t.Fatalf("expected second enqueue to fail")
	}
	close(block)
	if err := dispatcher.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() err=%v", err)
	}
}
