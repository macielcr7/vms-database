package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/macielcr7/vms-database/internal/app"
	"github.com/macielcr7/vms-database/internal/config"
	grpciface "github.com/macielcr7/vms-database/internal/infra/api/grpc"
	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	httpobservability "github.com/macielcr7/vms-database/internal/infra/api/http/observability"
	"github.com/macielcr7/vms-database/internal/infra/database/mysql"
	prometheusmetrics "github.com/macielcr7/vms-database/internal/infra/metrics/prometheus"
	alertemail "github.com/macielcr7/vms-database/internal/infra/notification/email"
	alertfanout "github.com/macielcr7/vms-database/internal/infra/notification/fanout"
	alertpagerduty "github.com/macielcr7/vms-database/internal/infra/notification/pagerduty"
	alertrouting "github.com/macielcr7/vms-database/internal/infra/notification/routing"
	alertslack "github.com/macielcr7/vms-database/internal/infra/notification/slack"
	alertwebhook "github.com/macielcr7/vms-database/internal/infra/notification/webhook"
	otelsetup "github.com/macielcr7/vms-database/internal/infra/observability/otel"
	mysqlcamera "github.com/macielcr7/vms-database/internal/infra/repository/catalog/camera/mysql"
	mysqlcondominium "github.com/macielcr7/vms-database/internal/infra/repository/catalog/condominium/mysql"
	mysqldvr "github.com/macielcr7/vms-database/internal/infra/repository/catalog/dvr/mysql"
	mysqlactivitylog "github.com/macielcr7/vms-database/internal/infra/repository/iam/activity_log/mysql"
	mysqlexternalidentity "github.com/macielcr7/vms-database/internal/infra/repository/iam/external_identity/mysql"
	mysqlidentityprovider "github.com/macielcr7/vms-database/internal/infra/repository/iam/identity_provider/mysql"
	mysqlloginlockout "github.com/macielcr7/vms-database/internal/infra/repository/iam/login_lockout/mysql"
	mysqlpermission "github.com/macielcr7/vms-database/internal/infra/repository/iam/permission/mysql"
	mysqlrole "github.com/macielcr7/vms-database/internal/infra/repository/iam/role/mysql"
	mysqlrolepermission "github.com/macielcr7/vms-database/internal/infra/repository/iam/role_permission/mysql"
	mysqlserviceaccount "github.com/macielcr7/vms-database/internal/infra/repository/iam/service_account/mysql"
	mysqlsession "github.com/macielcr7/vms-database/internal/infra/repository/iam/session/mysql"
	mysqluser "github.com/macielcr7/vms-database/internal/infra/repository/iam/user/mysql"
	mysqlkey "github.com/macielcr7/vms-database/internal/infra/repository/idempotency/key/mysql"
	mysqllease "github.com/macielcr7/vms-database/internal/infra/repository/lease/dvr_engine_lease/mysql"
	mysqlbulkoperationjob "github.com/macielcr7/vms-database/internal/infra/repository/media/bulk_operation_job/mysql"
	mysqlcameragroup "github.com/macielcr7/vms-database/internal/infra/repository/media/camera_group/mysql"
	mysqlevidenceartifact "github.com/macielcr7/vms-database/internal/infra/repository/media/evidence_artifact/mysql"
	mysqllivestreamsession "github.com/macielcr7/vms-database/internal/infra/repository/media/live_stream_session/mysql"
	mysqllivewalllayout "github.com/macielcr7/vms-database/internal/infra/repository/media/live_wall_layout/mysql"
	mysqlmediamaintenance "github.com/macielcr7/vms-database/internal/infra/repository/media/maintenance/mysql"
	mysqlperiodrecording "github.com/macielcr7/vms-database/internal/infra/repository/media/period_recording/mysql"
	mysqlperiodrun "github.com/macielcr7/vms-database/internal/infra/repository/media/period_run/mysql"
	mysqlrecording "github.com/macielcr7/vms-database/internal/infra/repository/media/recording/mysql"
	mysqlrecordingpolicy "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_policy/mysql"
	mysqlrecordingpolicybinding "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_policy_binding/mysql"
	mysqlrecordingschedule "github.com/macielcr7/vms-database/internal/infra/repository/media/recording_schedule/mysql"
	mysqlreplay "github.com/macielcr7/vms-database/internal/infra/repository/media/replay_session/mysql"
	mysqlschedulerun "github.com/macielcr7/vms-database/internal/infra/repository/media/schedule_run/mysql"
	mysqlsystemalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	mysqlsystemconfig "github.com/macielcr7/vms-database/internal/infra/repository/system/system_config/mysql"
	mysqlsystemwebhook "github.com/macielcr7/vms-database/internal/infra/repository/system/system_webhook/mysql"
	adaptersecurity "github.com/macielcr7/vms-database/internal/infra/security"
	adaptertime "github.com/macielcr7/vms-database/internal/infra/time"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"google.golang.org/grpc"
)

func main() {
	// Public distribution: keep the create-user entry point.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "create-user":
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			err := createUser(ctx, os.Args[2:], os.Stdin, os.Stdout, os.Stderr, os.Getenv("MYSQL_DSN"))
			cancel()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case "accounts", "control-data", "rotate-sso-client-secrets":
			// Existing commands are dispatched below.
		default:
			fmt.Fprintln(os.Stderr, "usage: vms-database [create-user|accounts|control-data|rotate-sso-client-secrets]")
			os.Exit(2)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: parseLogLevel(os.Getenv("LOG_LEVEL")),
	}))
	slog.SetDefault(logger)

	if len(os.Args) > 1 && os.Args[1] == "accounts" {
		if err := runAccounts(ctx, os.Args[2:], os.Stdin, os.Stdout); err != nil {
			logger.Error("account provisioning failed", "err", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "control-data" {
		if err := runControlData(ctx, os.Args[2:], os.Stdout, os.Stderr); err != nil {
			logger.Error("control data maintenance failed", "err", err)
			os.Exit(1)
		}
		return
	}

	rotateSSOSecrets := len(os.Args) > 1 && os.Args[1] == "rotate-sso-client-secrets"
	if rotateSSOSecrets && len(os.Args) != 2 {
		logger.Error("usage: vms-database rotate-sso-client-secrets")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}
	identityProviderSecrets, err := mysqlidentityprovider.NewSecretCipher(cfg.SSOClientSecretActiveKeyID, cfg.SSOClientSecretKeys)
	if err != nil {
		logger.Error("sso encryption configuration failed", "err", err)
		os.Exit(1)
	}

	shutdownOTEL, err := otelsetup.Setup(ctx, "vms-database")
	if err != nil {
		logger.Error("otel setup failed", "err", err)
		os.Exit(1)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownOTEL(shutdownCtx); err != nil {
			logger.Error("otel shutdown failed", "err", err)
		}
	}()

	db, err := mysql.OpenContext(ctx, cfg.MySQLDSN)
	if err != nil {
		logger.Error("mysql open failed", "err", err)
		os.Exit(1)
	}
	if rotateSSOSecrets {
		defer db.Close()
		count, err := mysqlidentityprovider.New(db, identityProviderSecrets).RotateClientSecrets(ctx)
		if err != nil {
			logger.Error("sso client secret rotation failed", "err", err)
			os.Exit(1)
		}
		logger.Info("sso client secret rotation complete", "credentials_updated", count)
		return
	}

	if err := verifyAccounts(ctx, db, os.Getenv("VMS_ACCOUNT_MODE")); err != nil {
		logger.Error("account verification failed", "err", err)
		os.Exit(1)
	}

	metricsRegistry, err := prometheusmetrics.New(db)
	if err != nil {
		logger.Error("metrics registry init failed", "err", err)
		os.Exit(1)
	}
	db.SetQueryObserver(metricsRegistry)

	systemAlertRepo := mysqlsystemalert.New(db)
	systemWebhookRepo := mysqlsystemwebhook.New(db)
	dynamicCalendarProvider := alertrouting.NewSystemConfigDynamicCalendarProvider(
		mysqlsystemconfig.New(db),
		time.Duration(cfg.AlertDynamicConfigCacheSec)*time.Second,
	)

	alertWebhook, err := alertwebhook.New(alertwebhook.Config{
		Enabled:                 cfg.AlertWebhookEnabled,
		URL:                     cfg.AlertWebhookURL,
		BearerToken:             cfg.AlertWebhookBearerToken,
		Secret:                  cfg.AlertWebhookSecret,
		Timeout:                 time.Duration(cfg.AlertWebhookTimeoutSec) * time.Second,
		QueueSize:               cfg.AlertWebhookQueueSize,
		AlertWebhookMinSeverity: cfg.AlertWebhookMinSeverity,
	}, systemWebhookRepo, metricsRegistry)
	if err != nil {
		logger.Error("alert webhook init failed", "err", err)
		os.Exit(1)
	}
	alertSlack, err := alertslack.New(alertslack.Config{
		Enabled:            cfg.AlertSlackEnabled,
		WebhookURL:         cfg.AlertSlackWebhookURL,
		Channel:            cfg.AlertSlackChannel,
		Timeout:            time.Duration(cfg.AlertSlackTimeoutSec) * time.Second,
		QueueSize:          cfg.AlertSlackQueueSize,
		DigestWindow:       time.Duration(cfg.AlertSlackDigestWindowSec) * time.Second,
		DigestMaxItems:     cfg.AlertSlackDigestMaxItems,
		NotifyAcknowledged: cfg.AlertSlackNotifyAcknowledged,
		NotifyResolved:     cfg.AlertSlackNotifyResolved,
		ReNotifyWindow:     time.Duration(cfg.AlertSlackReNotifySec) * time.Second,
		StateStore:         systemAlertRepo,
	}, metricsRegistry)
	if err != nil {
		logger.Error("alert slack init failed", "err", err)
		os.Exit(1)
	}
	alertEmail, err := alertemail.New(alertemail.Config{
		Enabled:            cfg.AlertEmailEnabled,
		SMTPHost:           cfg.AlertEmailSMTPHost,
		SMTPPort:           cfg.AlertEmailSMTPPort,
		SMTPUsername:       cfg.AlertEmailSMTPUsername,
		SMTPPassword:       cfg.AlertEmailSMTPPassword,
		From:               cfg.AlertEmailFrom,
		To:                 cfg.AlertEmailTo,
		SubjectPrefix:      cfg.AlertEmailSubjectPrefix,
		StartTLS:           cfg.AlertEmailStartTLS,
		Timeout:            time.Duration(cfg.AlertEmailTimeoutSec) * time.Second,
		QueueSize:          cfg.AlertEmailQueueSize,
		DigestWindow:       time.Duration(cfg.AlertEmailDigestWindowSec) * time.Second,
		DigestMaxItems:     cfg.AlertEmailDigestMaxItems,
		NotifyAcknowledged: cfg.AlertEmailNotifyAcknowledged,
		NotifyResolved:     cfg.AlertEmailNotifyResolved,
		ReNotifyWindow:     time.Duration(cfg.AlertEmailReNotifySec) * time.Second,
		StateStore:         systemAlertRepo,
	}, metricsRegistry)
	if err != nil {
		logger.Error("alert email init failed", "err", err)
		os.Exit(1)
	}
	alertPagerDuty, err := alertpagerduty.New(alertpagerduty.Config{
		Enabled:        cfg.AlertPagerDutyEnabled,
		EventsAPIURL:   cfg.AlertPagerDutyEventsAPIURL,
		APIURL:         cfg.AlertPagerDutyAPIURL,
		APIToken:       cfg.AlertPagerDutyAPIToken,
		FromEmail:      cfg.AlertPagerDutyFromEmail,
		WebhookEnabled: cfg.AlertPagerDutyWebhookEnabled,
		WebhookSecret:  cfg.AlertPagerDutyWebhookSecret,
		RoutingKey:     cfg.AlertPagerDutyRoutingKey,
		Timeout:        time.Duration(cfg.AlertPagerDutyTimeoutSec) * time.Second,
		QueueSize:      cfg.AlertPagerDutyQueueSize,
		ReNotifyWindow: time.Duration(cfg.AlertPagerDutyReNotifySec) * time.Second,
		AlertURLBase:   cfg.AlertPagerDutyAlertURLBase,
		RunbookURL:     cfg.AlertPagerDutyRunbookURL,
		StateStore:     systemAlertRepo,
	}, metricsRegistry)
	if err != nil {
		logger.Error("alert pagerduty init failed", "err", err)
		os.Exit(1)
	}
	openedAlertNotifier := alertfanout.New(
		alertrouting.New(alertWebhook, alertrouting.Policy{
			Channel:     "webhook",
			MinSeverity: cfg.AlertWebhookMinSeverity,
		}),
		alertrouting.New(alertSlack, alertrouting.Policy{
			Channel:                    "slack",
			MinSeverity:                cfg.AlertSlackMinSeverity,
			TypeMinSeverity:            cfg.AlertSlackTypeMinSeverity,
			MaintenanceWindow:          toRoutingWindow(cfg.AlertSlackMaintenanceUTC),
			MaintenanceSchedule:        toRoutingWeeklyWindows(cfg.AlertSlackMaintenanceScheduleUTC),
			MaintenanceCalendar:        toRoutingCalendarWindows(cfg.AlertSlackMaintenanceCalendarUTC),
			DynamicCalendarProvider:    dynamicCalendarProvider,
			MaintenanceAlertTypes:      cfg.AlertSlackMaintenanceType,
			MaintenanceBypassSeverity:  cfg.AlertSlackMaintenanceBypass,
			EscalationStateStore:       systemAlertRepo,
			EscalateFromChannel:        cfg.AlertSlackEscalateFromChannel,
			EscalateAfterNotifications: cfg.AlertSlackEscalateAfterNotifications,
			EscalationAlertTypes:       cfg.AlertSlackEscalationAlertTypes,
		}),
		alertrouting.New(alertEmail, alertrouting.Policy{
			Channel:                    "email",
			MinSeverity:                cfg.AlertEmailMinSeverity,
			TypeMinSeverity:            cfg.AlertEmailTypeMinSeverity,
			MaintenanceWindow:          toRoutingWindow(cfg.AlertEmailMaintenanceUTC),
			MaintenanceSchedule:        toRoutingWeeklyWindows(cfg.AlertEmailMaintenanceScheduleUTC),
			MaintenanceCalendar:        toRoutingCalendarWindows(cfg.AlertEmailMaintenanceCalendarUTC),
			DynamicCalendarProvider:    dynamicCalendarProvider,
			MaintenanceAlertTypes:      cfg.AlertEmailMaintenanceType,
			MaintenanceBypassSeverity:  cfg.AlertEmailMaintenanceBypass,
			EscalationStateStore:       systemAlertRepo,
			EscalateFromChannel:        cfg.AlertEmailEscalateFromChannel,
			EscalateAfterNotifications: cfg.AlertEmailEscalateAfterNotifications,
			EscalationAlertTypes:       cfg.AlertEmailEscalationAlertTypes,
		}),
		alertrouting.New(alertPagerDuty, alertrouting.Policy{
			Channel:     "pagerduty",
			MinSeverity: cfg.AlertPagerDutyMinSeverity,
		}),
	)
	repeatAlertNotifier := alertfanout.New(
		alertrouting.New(alertSlack, alertrouting.Policy{
			Channel:                    "slack",
			MinSeverity:                cfg.AlertSlackMinSeverity,
			TypeMinSeverity:            cfg.AlertSlackTypeMinSeverity,
			MaintenanceWindow:          toRoutingWindow(cfg.AlertSlackMaintenanceUTC),
			MaintenanceSchedule:        toRoutingWeeklyWindows(cfg.AlertSlackMaintenanceScheduleUTC),
			MaintenanceCalendar:        toRoutingCalendarWindows(cfg.AlertSlackMaintenanceCalendarUTC),
			DynamicCalendarProvider:    dynamicCalendarProvider,
			MaintenanceAlertTypes:      cfg.AlertSlackMaintenanceType,
			MaintenanceBypassSeverity:  cfg.AlertSlackMaintenanceBypass,
			EscalationStateStore:       systemAlertRepo,
			EscalateFromChannel:        cfg.AlertSlackEscalateFromChannel,
			EscalateAfterNotifications: cfg.AlertSlackEscalateAfterNotifications,
			EscalationAlertTypes:       cfg.AlertSlackEscalationAlertTypes,
		}),
		alertrouting.New(alertEmail, alertrouting.Policy{
			Channel:                    "email",
			MinSeverity:                cfg.AlertEmailMinSeverity,
			TypeMinSeverity:            cfg.AlertEmailTypeMinSeverity,
			MaintenanceWindow:          toRoutingWindow(cfg.AlertEmailMaintenanceUTC),
			MaintenanceSchedule:        toRoutingWeeklyWindows(cfg.AlertEmailMaintenanceScheduleUTC),
			MaintenanceCalendar:        toRoutingCalendarWindows(cfg.AlertEmailMaintenanceCalendarUTC),
			DynamicCalendarProvider:    dynamicCalendarProvider,
			MaintenanceAlertTypes:      cfg.AlertEmailMaintenanceType,
			MaintenanceBypassSeverity:  cfg.AlertEmailMaintenanceBypass,
			EscalationStateStore:       systemAlertRepo,
			EscalateFromChannel:        cfg.AlertEmailEscalateFromChannel,
			EscalateAfterNotifications: cfg.AlertEmailEscalateAfterNotifications,
			EscalationAlertTypes:       cfg.AlertEmailEscalationAlertTypes,
		}),
		alertrouting.New(alertPagerDuty, alertrouting.Policy{
			Channel:     "pagerduty",
			MinSeverity: cfg.AlertPagerDutyMinSeverity,
		}),
	)
	acknowledgedAlertNotifier := alertfanout.NewAcknowledged(alertWebhook, alertSlack, alertEmail, alertPagerDuty)
	resolvedAlertNotifier := alertfanout.NewResolved(alertPagerDuty, alertWebhook, alertSlack, alertEmail)

	admissionController := admission.New(metricsRegistry)
	srv := grpc.NewServer(
		grpc.MaxRecvMsgSize(admission.MaxMessageBytes),
		grpc.MaxSendMsgSize(admission.MaxMessageBytes),
		grpc.MaxConcurrentStreams(64),
		grpc.StatsHandler(otelgrpc.NewServerHandler()),
		grpc.StatsHandler(metricsRegistry.GRPCPayloadStats()),
		grpc.ChainUnaryInterceptor(
			grpciface.UnaryCorrelationInterceptor(),
			metricsRegistry.UnaryServerInterceptor(),
			grpciface.UnaryLoggingInterceptor(logger),
			admissionController.Unary,
		),
	)

	deps := grpciface.Deps{
		Condominiums: mysqlcondominium.New(db),
		Dvrs:         mysqldvr.New(db),
		Cameras:      mysqlcamera.New(db),

		Users:              mysqluser.New(db),
		ServiceAccounts:    mysqlserviceaccount.New(db),
		IdentityProviders:  mysqlidentityprovider.New(db, identityProviderSecrets),
		ExternalIdentities: mysqlexternalidentity.New(db),
		Roles:              mysqlrole.New(db),
		Permissions:        mysqlpermission.New(db),
		RolePermissions:    mysqlrolepermission.New(db),
		Sessions:           mysqlsession.New(db),
		LoginLockouts:      mysqlloginlockout.New(db),
		ActivityLogs:       mysqlactivitylog.New(db),

		Recordings:              mysqlrecording.New(db),
		MediaMaintenance:        mysqlmediamaintenance.New(db),
		ReplaySessions:          mysqlreplay.New(db),
		PeriodRecordings:        mysqlperiodrecording.New(db),
		PeriodRuns:              mysqlperiodrun.New(db),
		LiveStreamSessions:      mysqllivestreamsession.New(db),
		LiveWallLayouts:         mysqllivewalllayout.New(db),
		CameraGroups:            mysqlcameragroup.New(db),
		RecordingPolicies:       mysqlrecordingpolicy.New(db),
		RecordingPolicyBindings: mysqlrecordingpolicybinding.New(db),
		RecordingSchedules:      mysqlrecordingschedule.New(db),
		ScheduleRuns:            mysqlschedulerun.New(db),
		BulkOperationJobs:       mysqlbulkoperationjob.New(db),
		EvidenceArtifacts:       mysqlevidenceartifact.New(db),

		IdempotencyKeys: mysqlkey.New(db),
		Leases:          mysqllease.New(db),

		SystemConfig:   mysqlsystemconfig.New(db),
		SystemAlerts:   systemAlertRepo,
		SystemWebhooks: systemWebhookRepo,

		Hasher: adaptersecurity.BcryptPasswordHasher{},
		Clock:  adaptertime.SystemClock{},
	}

	handlers := grpciface.NewHandlers(deps, alertWebhook, openedAlertNotifier, repeatAlertNotifier, acknowledgedAlertNotifier, resolvedAlertNotifier)
	handlers.RegisterAll(srv)

	registrars := make([]func(*http.ServeMux), 0, 1)
	if pagerDutyWebhook := alertPagerDuty.WebhookHandler(); pagerDutyWebhook != nil {
		registrars = append(registrars, func(mux *http.ServeMux) {
			mux.Handle(alertpagerduty.DefaultWebhookPath, pagerDutyWebhook)
		})
	}

	metricsServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.MetricsPort),
		ReadHeaderTimeout: 5 * time.Second,
	}

	a, err := app.New(cfg, db, srv, metricsServer, alertWebhook, alertSlack, alertPagerDuty, alertEmail)
	if err != nil {
		logger.Error("app init failed", "err", err)
		os.Exit(1)
	}
	observabilityHandler, err := httpobservability.NewHandler(metricsRegistry.Handler(), a.Readiness(), registrars...)
	if err != nil {
		logger.Error("observability handler init failed", "err", err)
		os.Exit(1)
	}
	metricsServer.Handler = observabilityHandler
	a.SetReceptionRetention(systemAlertRepo)

	if err := a.RunContext(ctx); err != nil {
		logger.Error("app run failed", "err", err)
		os.Exit(1)
	}
}

func parseLogLevel(v string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "debug":
		return slog.LevelDebug
	case "", "info":
		return slog.LevelInfo
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func toRoutingWindow(window *config.DailyWindow) *alertrouting.Window {
	if window == nil {
		return nil
	}
	return &alertrouting.Window{
		StartMinute: window.StartMinute,
		EndMinute:   window.EndMinute,
	}
}

func toRoutingWeeklyWindows(items []config.WeeklyWindow) []alertrouting.WeeklyWindow {
	if len(items) == 0 {
		return nil
	}
	out := make([]alertrouting.WeeklyWindow, 0, len(items))
	for _, item := range items {
		days := make(map[time.Weekday]struct{}, len(item.Days))
		for day := range item.Days {
			days[day] = struct{}{}
		}
		out = append(out, alertrouting.WeeklyWindow{
			Days:        days,
			StartMinute: item.StartMinute,
			EndMinute:   item.EndMinute,
		})
	}
	return out
}

func toRoutingCalendarWindows(items []config.CalendarWindow) []alertrouting.CalendarWindow {
	if len(items) == 0 {
		return nil
	}
	out := make([]alertrouting.CalendarWindow, 0, len(items))
	for _, item := range items {
		out = append(out, alertrouting.CalendarWindow{
			Start: item.Start.UTC(),
			End:   item.End.UTC(),
		})
	}
	return out
}
