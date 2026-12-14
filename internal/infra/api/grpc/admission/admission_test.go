package admission

import (
	"context"
	"testing"
	"time"

	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestUnaryAdmissionSeparatesBusyBulkFromLeaseHeartbeatAndAuth(t *testing.T) {
	metrics := &queueObserver{queued: make(chan Class, 1)}
	controller := newController(metrics, map[Class]limits{
		Bulk:      {inFlight: 1, queued: 1, timeout: time.Second},
		Lease:     {inFlight: 1, timeout: time.Second},
		Heartbeat: {inFlight: 1, timeout: time.Second},
		Auth:      {inFlight: 1, timeout: time.Second},
	})
	method := &grpc.UnaryServerInfo{FullMethod: mediapb.VmsDatabaseMediaService_ListBulkOperationJobItems_FullMethodName}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	entered, release := make(chan struct{}), make(chan struct{})
	active := make(chan error, 1)
	go func() {
		_, err := controller.Unary(ctx, nil, method, func(ctx context.Context, _ any) (any, error) {
			close(entered)
			select {
			case <-release:
				return nil, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
		active <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("bulk handler did not start")
	}

	queuedCtx, cancelQueued := context.WithCancel(ctx)
	defer cancelQueued()
	queued := make(chan error, 1)
	go func() {
		_, err := controller.Unary(queuedCtx, nil, method, func(context.Context, any) (any, error) {
			return nil, status.Error(codes.Internal, "queued call ran before capacity was free")
		})
		queued <- err
	}()
	select {
	case class := <-metrics.queued:
		if class != Bulk {
			t.Fatalf("queued class = %s, want bulk", class)
		}
	case <-time.After(time.Second):
		t.Fatal("bulk call did not queue")
	}

	success := func(context.Context, any) (any, error) { return nil, nil }
	if _, err := controller.Unary(ctx, nil, method, success); status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("bulk overflow = %v", err)
	}
	for _, name := range []string{
		leasepb.VmsDatabaseLeaseService_AcquireOrRenewDvrLease_FullMethodName,
		mediapb.VmsDatabaseMediaService_RenewLiveStreamSession_FullMethodName,
		authpb.VmsDatabaseAuthService_AuthenticateUser_FullMethodName,
	} {
		if _, err := controller.Unary(ctx, nil, &grpc.UnaryServerInfo{FullMethod: name}, success); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	cancelQueued()
	if err := <-queued; status.Code(err) != codes.Canceled {
		t.Fatalf("canceled queue = %v", err)
	}
	close(release)
	if err := <-active; err != nil {
		t.Fatal(err)
	}
	if _, err := controller.Unary(ctx, nil, method, success); err != nil {
		t.Fatalf("bulk capacity was not released: %v", err)
	}
}

func TestUnaryDeadlineStartsWithoutCallerDeadlineAndPreservesAnEarlierOne(t *testing.T) {
	method := &grpc.UnaryServerInfo{FullMethod: mediapb.VmsDatabaseMediaService_GetBulkOperationJob_FullMethodName}
	controller := newController(nil, map[Class]limits{
		Bulk: {inFlight: 1, timeout: 25 * time.Millisecond},
	})
	_, err := controller.Unary(t.Context(), nil, method, func(ctx context.Context, _ any) (any, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("server deadline was missing")
		}
		<-ctx.Done()
		return nil, status.Error(codes.Internal, "repository mapped the context error")
	})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("server deadline = %v", err)
	}

	controller = New(nil)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	want, _ := ctx.Deadline()
	if _, err := controller.Unary(ctx, nil, method, func(ctx context.Context, _ any) (any, error) {
		if got, ok := ctx.Deadline(); !ok || !got.Equal(want) {
			t.Fatalf("deadline = %v, want %v", got, want)
		}
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
}

type queueObserver struct {
	queued chan Class
}

func (*queueObserver) AddGRPCInFlight(Class, int) {}

func (o *queueObserver) AddGRPCQueued(class Class, delta int) {
	if delta == 1 {
		o.queued <- class
	}
}

func (*queueObserver) RejectGRPCAdmission(Class) {}
