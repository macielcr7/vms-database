package digest

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	"github.com/macielcr7/vms-database/internal/infra/notification/workqueue"
)

// Handler delivers a batch or accounts for its discard if ctx was canceled during shutdown.
type Handler func(context.Context, []domainsystem.Alert)

type Dispatcher struct {
	queue    *workqueue.Worker[domainsystem.Alert]
	window   time.Duration
	maxItems int
	handler  Handler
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
		window:   window,
		maxItems: maxItems,
		handler:  handler,
	}
	dispatcher.queue = workqueue.Start(queueSize, dispatcher.worker)
	return dispatcher
}

func (d *Dispatcher) Enqueue(alert domainsystem.Alert) bool {
	if d == nil {
		return false
	}

	return d.queue.Enqueue(alert) == workqueue.Accepted
}

func (d *Dispatcher) Shutdown(ctx context.Context) error {
	if d == nil {
		return nil
	}

	d.queue.Stop()
	return d.queue.Wait(ctx)
}

// Context returns the lifetime of the delivery worker.
func (d *Dispatcher) Context() context.Context {
	return d.queue.Context()
}

func (d *Dispatcher) worker(ctx context.Context, items <-chan domainsystem.Alert, _ <-chan struct{}) {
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
		d.handler(ctx, out)
	}

	for {
		select {
		case alert, ok := <-items:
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
