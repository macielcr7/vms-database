package admission

import (
	"context"
	"strings"
	"time"

	authpb "github.com/macielcr7/vms-proto-go/gen/database/auth"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
	leasepb "github.com/macielcr7/vms-proto-go/gen/database/lease"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	periodpb "github.com/macielcr7/vms-proto-go/gen/database/period_run"
	schedulepb "github.com/macielcr7/vms-proto-go/gen/database/schedule_run"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// MaxMessageBytes is the protobuf message budget in both transport directions.
const MaxMessageBytes = 4 * 1024 * 1024

// Class identifies methods that share an admission budget.
type Class string

const (
	Health    Class = "health"
	Lease     Class = "lease"
	Heartbeat Class = "heartbeat"
	Auth      Class = "auth"
	Standard  Class = "standard"
	Bulk      Class = "bulk"
)

// Observer records admission state using a bounded class label.
type Observer interface {
	AddGRPCInFlight(class Class, delta int)
	AddGRPCQueued(class Class, delta int)
	RejectGRPCAdmission(class Class)
}

type limits struct {
	inFlight int
	queued   int
	timeout  time.Duration
}

type gate struct {
	inFlight chan struct{}
	queued   chan struct{}
	timeout  time.Duration
}

// Controller is shared by all connections on the server.
type Controller struct {
	gates   map[Class]gate
	metrics Observer
}

// New sets per-replica concurrency budgets against the ten-connection MySQL pool.
func New(metrics Observer) *Controller {
	return newController(metrics, map[Class]limits{
		Lease:     {inFlight: 1, queued: 16, timeout: 2 * time.Second},
		Heartbeat: {inFlight: 2, queued: 16, timeout: 2 * time.Second},
		Auth:      {inFlight: 2, queued: 16, timeout: 3 * time.Second},
		Standard:  {inFlight: 2, queued: 32, timeout: 5 * time.Second},
		Bulk:      {inFlight: 2, queued: 8, timeout: 10 * time.Second},
	})
}

func newController(metrics Observer, policies map[Class]limits) *Controller {
	c := &Controller{gates: make(map[Class]gate, len(policies)), metrics: metrics}
	for class, policy := range policies {
		c.gates[class] = gate{
			inFlight: make(chan struct{}, policy.inFlight),
			queued:   make(chan struct{}, policy.queued),
			timeout:  policy.timeout,
		}
	}
	return c
}

// Classify returns the admission class for a fully qualified gRPC method.
func Classify(fullMethod string) Class {
	service, _, _ := strings.Cut(strings.TrimPrefix(fullMethod, "/"), "/")
	switch service {
	case "grpc.health.v1.Health":
		return Health
	case leasepb.VmsDatabaseLeaseService_ServiceDesc.ServiceName:
		return Lease
	case authpb.VmsDatabaseAuthService_ServiceDesc.ServiceName:
		switch fullMethod {
		case authpb.VmsDatabaseAuthService_ListUserActivityLogs_FullMethodName,
			authpb.VmsDatabaseAuthService_ListUserActivityLogsPage_FullMethodName,
			authpb.VmsDatabaseAuthService_CountUserActivityLogs_FullMethodName:
			return Bulk
		case authpb.VmsDatabaseAuthService_CreateUserActivityLog_FullMethodName:
			return Standard
		default:
			return Auth
		}
	case periodpb.VmsDatabasePeriodRunService_ServiceDesc.ServiceName,
		schedulepb.VmsDatabaseScheduleRunService_ServiceDesc.ServiceName:
		return Bulk
	}
	switch fullMethod {
	case iampb.VmsDatabaseIamService_IssueServiceAccountSecret_FullMethodName:
		return Auth
	case mediapb.VmsDatabaseMediaService_RenewLiveStreamSession_FullMethodName,
		mediapb.VmsDatabaseMediaService_CheckLiveStreamSessionActive_FullMethodName:
		return Heartbeat
	case corepb.VmsDatabaseCoreService_ListDvrHealthPage_FullMethodName,
		corepb.VmsDatabaseCoreService_ListCameraHealthPage_FullMethodName,
		systempb.VmsDatabaseSystemService_ListSystemFleetInventory_FullMethodName,
		systempb.VmsDatabaseSystemService_UpsertSystemDeviceHealthSnapshots_FullMethodName,
		systempb.VmsDatabaseSystemService_ListSystemWebhookEndpoints_FullMethodName,
		systempb.VmsDatabaseSystemService_ListSystemWebhookDeliveries_FullMethodName,
		mediapb.VmsDatabaseMediaService_CreateBulkOperationJob_FullMethodName,
		mediapb.VmsDatabaseMediaService_GetBulkOperationJob_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListBulkOperationJobs_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListBulkOperationJobItems_FullMethodName,
		mediapb.VmsDatabaseMediaService_UpdateBulkOperationJob_FullMethodName,
		mediapb.VmsDatabaseMediaService_UpdateBulkOperationJobItem_FullMethodName,
		mediapb.VmsDatabaseMediaService_RecordBulkOperationJobProgress_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListDueRecordingSchedules_FullMethodName,
		mediapb.VmsDatabaseMediaService_UpdateRecordingScheduleRun_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListExpiredLiveStreamSessions_FullMethodName,
		mediapb.VmsDatabaseMediaService_DeleteExpiredLiveStreamSession_FullMethodName,
		mediapb.VmsDatabaseMediaService_DeferExpiredLiveStreamSession_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListPendingConversionRecordings_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListPendingConversionReplaySessions_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListExpiredRecordings_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListExpiredReplaySessions_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListConversionReconcileCandidates_FullMethodName,
		mediapb.VmsDatabaseMediaService_PrepareConversionReconcile_FullMethodName,
		mediapb.VmsDatabaseMediaService_ListRetentionCandidates_FullMethodName,
		mediapb.VmsDatabaseMediaService_ReserveRetention_FullMethodName,
		mediapb.VmsDatabaseMediaService_FinishRetention_FullMethodName:
		return Bulk
	default:
		return Standard
	}
}

// Unary bounds both queueing and execution and preserves earlier client deadlines.
func (c *Controller) Unary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	class := Classify(info.FullMethod)
	g, controlled := c.gates[class]
	if !controlled {
		return handler(ctx, req)
	}

	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	if err := c.acquire(ctx, class, g); err != nil {
		return nil, err
	}
	defer func() {
		if c.metrics != nil {
			c.metrics.AddGRPCInFlight(class, -1)
		}
		<-g.inFlight
	}()
	if c.metrics != nil {
		c.metrics.AddGRPCInFlight(class, 1)
	}
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	resp, err := handler(ctx, req)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, status.FromContextError(ctxErr).Err()
	}
	return resp, err
}

func (c *Controller) acquire(ctx context.Context, class Class, g gate) error {
	if err := ctx.Err(); err != nil {
		return status.FromContextError(err).Err()
	}
	select {
	case g.inFlight <- struct{}{}:
		return nil
	default:
	}
	select {
	case g.queued <- struct{}{}:
		if c.metrics != nil {
			c.metrics.AddGRPCQueued(class, 1)
		}
		defer func() {
			if c.metrics != nil {
				c.metrics.AddGRPCQueued(class, -1)
			}
			<-g.queued
		}()
	default:
		if c.metrics != nil {
			c.metrics.RejectGRPCAdmission(class)
		}
		return status.Errorf(codes.ResourceExhausted, "database %s RPC capacity exhausted", class)
	}
	select {
	case g.inFlight <- struct{}{}:
		return nil
	case <-ctx.Done():
		return status.FromContextError(ctx.Err()).Err()
	}
}
