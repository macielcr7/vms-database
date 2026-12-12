package workqueue

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorker_ConcurrentAdmissionAndShutdown(t *testing.T) {
	for _, scenario := range []struct {
		name string
		fill bool
	}{
		{name: "empty"},
		{name: "full", fill: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			for range 50 {
				var admitted atomic.Int32
				var drained int32
				worker := Start(1, func(_ context.Context, items <-chan int, stopping <-chan struct{}) {
					<-stopping
					for range items {
						drained++
					}
				})
				if scenario.fill {
					if worker.Enqueue(1) != Accepted {
						t.Fatal("could not fill the queue")
					}
					admitted.Add(1)
				}

				start := make(chan struct{})
				var producers sync.WaitGroup
				for range 8 {
					producers.Go(func() {
						<-start
						if worker.Enqueue(2) == Accepted {
							admitted.Add(1)
						}
					})
				}
				close(start)
				worker.Stop()
				producers.Wait()

				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				err := worker.Wait(ctx)
				cancel()
				if err != nil {
					t.Fatal(err)
				}
				if drained != admitted.Load() {
					t.Fatalf("drained = %d, admitted = %d", drained, admitted.Load())
				}
				if worker.Enqueue(3) != Closed {
					t.Fatal("queue accepted an item after shutdown")
				}
			}
		})
	}
}
