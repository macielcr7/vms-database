// Package workqueue coordinates non-blocking admission and worker shutdown.
package workqueue

import (
	"context"
	"sync"
)

// Admission describes the result of an enqueue attempt.
type Admission int

const (
	Closed Admission = iota
	Full
	Accepted
)

// Worker owns a bounded queue and a context for its work.
type Worker[T any] struct {
	mu       sync.Mutex
	closed   bool
	items    chan T
	stopping chan struct{}
	done     chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
}

// Start runs work until it drains the closed queue or its context is canceled.
// The stopping channel closes as soon as shutdown starts, before work is canceled.
func Start[T any](capacity int, work func(context.Context, <-chan T, <-chan struct{})) *Worker[T] {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Worker[T]{
		items:    make(chan T, capacity),
		stopping: make(chan struct{}),
		done:     make(chan struct{}),
		ctx:      ctx,
		cancel:   cancel,
	}
	go func() {
		defer close(w.done)
		defer cancel()
		work(ctx, w.items, w.stopping)
	}()
	return w
}

// Context returns the context canceled when the worker is forced to stop or exits.
func (w *Worker[T]) Context() context.Context {
	return w.ctx
}

// Enqueue attempts a send while holding the same lock used to close the queue.
func (w *Worker[T]) Enqueue(item T) Admission {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return Closed
	}
	select {
	case w.items <- item:
		return Accepted
	default:
		return Full
	}
}

// Stop closes admission and lets the worker drain accepted items.
func (w *Worker[T]) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.closed {
		w.closed = true
		close(w.stopping)
		close(w.items)
	}
}

// Wait returns when the worker finishes or cancels it if the shutdown window expires.
func (w *Worker[T]) Wait(ctx context.Context) error {
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		select {
		case <-w.done:
			return nil
		default:
			w.cancel()
			return ctx.Err()
		}
	}
}
