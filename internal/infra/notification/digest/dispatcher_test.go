package digest

import (
	"context"
	"errors"
	"testing"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

func TestDispatcher_FlushesByMaxItems(t *testing.T) {
	done := make(chan []domainsystem.Alert, 1)
	dispatcher := New(10, time.Minute, 2, func(_ context.Context, alerts []domainsystem.Alert) {
		done <- alerts
	})
	defer dispatcher.Shutdown(context.Background())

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
	dispatcher := New(10, time.Minute, 10, func(_ context.Context, alerts []domainsystem.Alert) {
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
	started := make(chan struct{})
	block := make(chan struct{})
	dispatcher := New(1, time.Minute, 1, func(_ context.Context, alerts []domainsystem.Alert) {
		if alerts[0].ID == 1 {
			close(started)
			<-block
		}
	})
	defer dispatcher.Shutdown(context.Background())
	defer close(block)
	if !dispatcher.Enqueue(domainsystem.Alert{ID: 1}) {
		t.Fatalf("enqueue 1 failed")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first delivery did not start")
	}
	if !dispatcher.Enqueue(domainsystem.Alert{ID: 2}) {
		t.Fatal("second alert should fit in the queue")
	}
	if dispatcher.Enqueue(domainsystem.Alert{ID: 3}) {
		t.Fatal("third alert should be rejected without waiting")
	}
}

func TestDispatcher_ShutdownCancelsInFlightAndDiscardsBufferedAlerts(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan error, 1)
	var discarded []uint64
	dispatcher := New(1, time.Minute, 1, func(ctx context.Context, alerts []domainsystem.Alert) {
		if alerts[0].ID == 1 {
			close(started)
			<-ctx.Done()
			canceled <- ctx.Err()
			return
		}
		if ctx.Err() != nil {
			discarded = append(discarded, alerts[0].ID)
		}
	})
	if !dispatcher.Enqueue(domainsystem.Alert{ID: 1}) {
		t.Fatal("could not enqueue first alert")
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first delivery did not start")
	}
	if !dispatcher.Enqueue(domainsystem.Alert{ID: 2}) {
		t.Fatal("could not enqueue second alert")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := dispatcher.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown() error = %v, want deadline exceeded", err)
	}
	waitCtx, waitCancel := context.WithTimeout(context.Background(), time.Second)
	defer waitCancel()
	if err := dispatcher.Shutdown(waitCtx); err != nil {
		t.Fatalf("waiting for canceled worker: %v", err)
	}
	if err := <-canceled; !errors.Is(err, context.Canceled) {
		t.Fatalf("delivery error = %v, want canceled", err)
	}
	if len(discarded) != 1 || discarded[0] != 2 {
		t.Fatalf("discarded alerts = %v, want [2]", discarded)
	}
}
