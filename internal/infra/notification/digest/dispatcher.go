package digest

import (
	"context"
	"sync"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type Handler func([]domainsystem.Alert)

type Dispatcher struct {
	queue    chan domainsystem.Alert
	window   time.Duration
	maxItems int
	handler  Handler

	mu     sync.RWMutex
	closed bool
	wg     sync.WaitGroup
}

func New(queueSize int, window time.Duration, maxItems int, handler Handler) *Dispatcher {
	if queueSize <= 0 {
		queueSize = 100
	}
	if maxItems <= 0 {
		maxItems = 1
	}
	if handler == nil {
		return nil
	}

	dispatcher := &Dispatcher{
		queue:    make(chan domainsystem.Alert, queueSize),
		window:   window,
		maxItems: maxItems,
		handler:  handler,
	}
	dispatcher.wg.Add(1)
	go dispatcher.worker()
	return dispatcher
}

func (d *Dispatcher) Enqueue(alert domainsystem.Alert) bool {
	if d == nil {
		return false
	}

	d.mu.RLock()
	if d.closed {
		d.mu.RUnlock()
		return false
	}
	ch := d.queue
	d.mu.RUnlock()

	select {
	case ch <- alert:
		return true
	default:
		return false
	}
}

func (d *Dispatcher) Shutdown(ctx context.Context) error {
	if d == nil {
		return nil
	}

	d.mu.Lock()
	if !d.closed {
		d.closed = true
		close(d.queue)
	}
	d.mu.Unlock()

	done := make(chan struct{})
	go func() {
		defer close(done)
		d.wg.Wait()
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Dispatcher) worker() {
	defer d.wg.Done()

	var (
		batch  []domainsystem.Alert
		timer  *time.Timer
		timerC <-chan time.Time
	)

	stopTimer := func() {
		if timer == nil {
			timerC = nil
			return
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timerC = nil
	}

	startTimer := func() {
		if d.window <= 0 {
			return
		}
		if timer == nil {
			timer = time.NewTimer(d.window)
		} else {
			timer.Reset(d.window)
		}
		timerC = timer.C
	}

	flush := func() {
		if len(batch) == 0 {
			stopTimer()
			return
		}
		out := append([]domainsystem.Alert(nil), batch...)
		batch = batch[:0]
		stopTimer()
		d.handler(out)
	}

	for {
		select {
		case alert, ok := <-d.queue:
			if !ok {
				flush()
				if timer != nil {
					timer.Stop()
				}
				return
			}

			batch = append(batch, alert)
			if len(batch) == 1 {
				startTimer()
			}
			if d.window <= 0 || len(batch) >= d.maxItems {
				flush()
			}
		case <-timerC:
			flush()
		}
	}
}
