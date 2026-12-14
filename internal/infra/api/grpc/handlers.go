package grpc

import (
	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	usecasewebhook "github.com/macielcr7/vms-database/internal/application/usecase/system/webhook"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	grpcatalog "github.com/macielcr7/vms-database/internal/infra/api/grpc/catalog"
	grpccore "github.com/macielcr7/vms-database/internal/infra/api/grpc/core"
	grpcengine "github.com/macielcr7/vms-database/internal/infra/api/grpc/engine"
	grpciam "github.com/macielcr7/vms-database/internal/infra/api/grpc/iam"
	grpcauth "github.com/macielcr7/vms-database/internal/infra/api/grpc/iam/auth"
	grpcidempotency "github.com/macielcr7/vms-database/internal/infra/api/grpc/idempotency"
	grpclease "github.com/macielcr7/vms-database/internal/infra/api/grpc/lease"
	grpcmedia "github.com/macielcr7/vms-database/internal/infra/api/grpc/media"
	grpcperiodrun "github.com/macielcr7/vms-database/internal/infra/api/grpc/period_run"
	grpcschedulerun "github.com/macielcr7/vms-database/internal/infra/api/grpc/schedule_run"
	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	periodrunpb "github.com/macielcr7/vms-proto-go/gen/database/period_run"
	"google.golang.org/grpc"
)

type Handlers struct {
	core        *grpccore.CoreHandler
	catalog     *grpcatalog.CatalogHandler
	iam         *grpciam.IamHandler
	idempotency *grpcidempotency.IdempotencyHandler
	lease       *grpclease.LeaseHandler
	media       *grpcmedia.MediaHandler
	scheduleRun *grpcschedulerun.Handler
	periodRun   *grpcperiodrun.Handler
	auth        *grpcauth.AuthHandler
	engine      *grpcengine.EngineHandler
	system      *grpcsystem.SystemHandler
}

func NewHandlers(deps Deps, webhookTester usecasewebhook.EndpointTester, openedAlertNotifier portnotification.AlertNotifier, repeatAlertNotifier portnotification.AlertNotifier, acknowledgedAlertNotifier portnotification.AcknowledgedAlertNotifier, resolvedAlertNotifier portnotification.ResolvedAlertNotifier) *Handlers {
	core := grpccore.NewCoreHandler(deps.Dvrs, deps.Cameras)
	catalog := grpcatalog.NewCatalogHandler(deps.Condominiums, deps.Dvrs, deps.Cameras)
	iam := grpciam.NewIamHandler(deps.Users, deps.ServiceAccounts, deps.IdentityProviders, deps.ExternalIdentities, deps.Roles, deps.Permissions, deps.RolePermissions, deps.Hasher)
	idempotency := grpcidempotency.NewIdempotencyHandler(deps.IdempotencyKeys)
	lease := grpclease.NewLeaseHandler(deps.Leases)
	media := grpcmedia.NewMediaHandler(
		deps.Dvrs,
		deps.Cameras,
		deps.Recordings,
		deps.ReplaySessions,
		deps.PeriodRecordings,
		deps.LiveStreamSessions,
		deps.LiveWallLayouts,
		deps.CameraGroups,
		deps.RecordingPolicies,
		deps.RecordingPolicyBindings,
		deps.RecordingSchedules,
		deps.BulkOperationJobs,
		deps.EvidenceArtifacts,
		deps.Clock,
	).WithMediaMaintenance(deps.MediaMaintenance)
	if repo, ok := deps.SystemAlerts.(portssystem.ConversionAlertRepository); ok {
		media.WithConversionAlertRecovery(usecasealert.ResolveRecoveredConversionUseCase{Repo: repo, ResolvedNotifier: resolvedAlertNotifier})
	}
	auth := grpcauth.NewAuthHandler(deps.Users, deps.ServiceAccounts, deps.Sessions, deps.LoginLockouts, deps.ActivityLogs, deps.Hasher, deps.Clock)
	engine := grpcengine.NewEngineHandler(core)
	system := grpcsystem.NewSystemHandler(deps.SystemConfig, deps.SystemAlerts, deps.SystemWebhooks, webhookTester, openedAlertNotifier, repeatAlertNotifier, acknowledgedAlertNotifier, resolvedAlertNotifier)

	return &Handlers{
		core:        core,
		catalog:     catalog,
		iam:         iam,
		idempotency: idempotency,
		lease:       lease,
		media:       media,
		scheduleRun: grpcschedulerun.NewHandler(deps.ScheduleRuns),
		periodRun:   grpcperiodrun.NewHandler(deps.PeriodRuns),
		auth:        auth,
		engine:      engine,
		system:      system,
	}
}

func (h *Handlers) RegisterAll(s *grpc.Server) {
	h.core.Register(s)
	h.catalog.Register(s)
	h.iam.Register(s)
	h.idempotency.Register(s)
	h.lease.Register(s)
	h.media.Register(s)
	h.scheduleRun.Register(s)
	periodrunpb.RegisterVmsDatabasePeriodRunServiceServer(s, h.periodRun)
	h.auth.Register(s)
	h.engine.Register(s)
	h.system.Register(s)
}
