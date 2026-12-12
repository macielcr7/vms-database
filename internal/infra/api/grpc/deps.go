package grpc

import (
	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	portsid "github.com/macielcr7/vms-database/internal/domain/repository/idempotency"
	portslease "github.com/macielcr7/vms-database/internal/domain/repository/lease"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type Deps struct {
	// Catalog/Core
	Condominiums portscatalog.CondominiumRepository
	Dvrs         portscatalog.DvrRepository
	Cameras      portscatalog.CameraRepository

	// IAM
	Users              portsiam.UserRepository
	ServiceAccounts    portsiam.ServiceAccountRepository
	IdentityProviders  portsiam.IdentityProviderRepository
	ExternalIdentities portsiam.ExternalIdentityRepository
	Roles              portsiam.RoleRepository
	Permissions        portsiam.PermissionRepository
	RolePermissions    portsiam.RolePermissionRepository
	Sessions           portsiam.SessionRepository
	LoginLockouts      portsiam.LoginLockoutRepository
	ActivityLogs       portsiam.ActivityLogRepository

	// Media
	Recordings              portsmedia.RecordingRepository
	MediaMaintenance        portsmedia.MediaMaintenanceRepository
	ReplaySessions          portsmedia.ReplaySessionRepository
	PeriodRecordings        portsmedia.PeriodRecordingRepository
	PeriodRuns              portsmedia.PeriodRunRepository
	LiveStreamSessions      portsmedia.LiveStreamSessionRepository
	LiveWallLayouts         portsmedia.LiveWallLayoutRepository
	CameraGroups            portsmedia.CameraGroupRepository
	RecordingPolicies       portsmedia.RecordingPolicyRepository
	RecordingPolicyBindings portsmedia.RecordingPolicyBindingRepository
	RecordingSchedules      portsmedia.RecordingScheduleRepository
	ScheduleRuns            portsmedia.ScheduleRunRepository
	BulkOperationJobs       portsmedia.BulkOperationJobRepository
	EvidenceArtifacts       portsmedia.EvidenceArtifactRepository

	// Idempotency
	IdempotencyKeys portsid.KeyRepository

	// Lease
	Leases portslease.DvrEngineLeaseRepository

	// System
	SystemConfig   portssystem.SystemConfigRepository
	SystemAlerts   portssystem.SystemAlertRepository
	SystemWebhooks portssystem.SystemWebhookRepository

	// Tech ports
	Hasher portssecurity.PasswordHasher
	Clock  portstime.Clock
}
