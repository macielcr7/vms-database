package config

import "testing"

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("GRPC_PORT", "")
	t.Setenv("METRICS_PORT", "")
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_WEBHOOK_ENABLED", "")
	t.Setenv("ALERT_WEBHOOK_URL", "")
	t.Setenv("ALERT_SLACK_ENABLED", "")
	t.Setenv("ALERT_SLACK_WEBHOOK_URL", "")
	t.Setenv("ALERT_PAGERDUTY_ENABLED", "")
	t.Setenv("ALERT_PAGERDUTY_ROUTING_KEY", "")
	t.Setenv("ALERT_EMAIL_ENABLED", "")
	t.Setenv("ALERT_EMAIL_SMTP_HOST", "")
	t.Setenv("ALERT_EMAIL_FROM", "")
	t.Setenv("ALERT_EMAIL_TO", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err=%v", err)
	}
	if cfg.GRPCPort != 50051 {
		t.Fatalf("GRPCPort=%d, want 50051", cfg.GRPCPort)
	}
	if cfg.MetricsPort != 9101 {
		t.Fatalf("MetricsPort=%d, want 9101", cfg.MetricsPort)
	}
	if cfg.MySQLDSN == "" {
		t.Fatalf("MySQLDSN should not be empty")
	}
	if cfg.AlertWebhookEnabled {
		t.Fatalf("AlertWebhookEnabled=%v want false", cfg.AlertWebhookEnabled)
	}
	if cfg.AlertWebhookSecret != "" {
		t.Fatalf("AlertWebhookSecret=%q want empty", cfg.AlertWebhookSecret)
	}
	if cfg.AlertWebhookTimeoutSec != 5 {
		t.Fatalf("AlertWebhookTimeoutSec=%d want 5", cfg.AlertWebhookTimeoutSec)
	}
	if cfg.AlertWebhookQueueSize != 100 {
		t.Fatalf("AlertWebhookQueueSize=%d want 100", cfg.AlertWebhookQueueSize)
	}
	if cfg.AlertWebhookMinSeverity != "low" {
		t.Fatalf("AlertWebhookMinSeverity=%q want low", cfg.AlertWebhookMinSeverity)
	}
	if cfg.AlertDynamicConfigCacheSec != 30 {
		t.Fatalf("AlertDynamicConfigCacheSec=%d want 30", cfg.AlertDynamicConfigCacheSec)
	}
	if cfg.AlertSlackEnabled {
		t.Fatalf("AlertSlackEnabled=%v want false", cfg.AlertSlackEnabled)
	}
	if cfg.AlertSlackTimeoutSec != 5 {
		t.Fatalf("AlertSlackTimeoutSec=%d want 5", cfg.AlertSlackTimeoutSec)
	}
	if cfg.AlertSlackQueueSize != 100 {
		t.Fatalf("AlertSlackQueueSize=%d want 100", cfg.AlertSlackQueueSize)
	}
	if cfg.AlertSlackMinSeverity != "high" {
		t.Fatalf("AlertSlackMinSeverity=%q want high", cfg.AlertSlackMinSeverity)
	}
	if cfg.AlertSlackDigestWindowSec != 15 {
		t.Fatalf("AlertSlackDigestWindowSec=%d want 15", cfg.AlertSlackDigestWindowSec)
	}
	if cfg.AlertSlackDigestMaxItems != 10 {
		t.Fatalf("AlertSlackDigestMaxItems=%d want 10", cfg.AlertSlackDigestMaxItems)
	}
	if cfg.AlertSlackNotifyAcknowledged {
		t.Fatalf("AlertSlackNotifyAcknowledged=%v want false", cfg.AlertSlackNotifyAcknowledged)
	}
	if cfg.AlertSlackNotifyResolved {
		t.Fatalf("AlertSlackNotifyResolved=%v want false", cfg.AlertSlackNotifyResolved)
	}
	if cfg.AlertSlackReNotifySec != 900 {
		t.Fatalf("AlertSlackReNotifySec=%d want 900", cfg.AlertSlackReNotifySec)
	}
	if len(cfg.AlertSlackTypeMinSeverity) != 0 {
		t.Fatalf("AlertSlackTypeMinSeverity=%v want empty", cfg.AlertSlackTypeMinSeverity)
	}
	if cfg.AlertSlackMaintenanceUTC != nil {
		t.Fatalf("AlertSlackMaintenanceUTC=%v want nil", cfg.AlertSlackMaintenanceUTC)
	}
	if len(cfg.AlertSlackMaintenanceScheduleUTC) != 0 {
		t.Fatalf("AlertSlackMaintenanceScheduleUTC=%v want empty", cfg.AlertSlackMaintenanceScheduleUTC)
	}
	if len(cfg.AlertSlackMaintenanceCalendarUTC) != 0 {
		t.Fatalf("AlertSlackMaintenanceCalendarUTC=%v want empty", cfg.AlertSlackMaintenanceCalendarUTC)
	}
	if cfg.AlertSlackMaintenanceBypass != "critical" {
		t.Fatalf("AlertSlackMaintenanceBypass=%q want critical", cfg.AlertSlackMaintenanceBypass)
	}
	if cfg.AlertSlackEscalateFromChannel != "" || cfg.AlertSlackEscalateAfterNotifications != 0 || len(cfg.AlertSlackEscalationAlertTypes) != 0 {
		t.Fatalf("unexpected slack escalation defaults: %+v", cfg)
	}
	if cfg.AlertPagerDutyEnabled {
		t.Fatalf("AlertPagerDutyEnabled=%v want false", cfg.AlertPagerDutyEnabled)
	}
	if cfg.AlertPagerDutyEventsAPIURL != "" {
		t.Fatalf("AlertPagerDutyEventsAPIURL=%q want empty", cfg.AlertPagerDutyEventsAPIURL)
	}
	if cfg.AlertPagerDutyAPIURL != "" {
		t.Fatalf("AlertPagerDutyAPIURL=%q want empty", cfg.AlertPagerDutyAPIURL)
	}
	if cfg.AlertPagerDutyAPIToken != "" {
		t.Fatalf("AlertPagerDutyAPIToken=%q want empty", cfg.AlertPagerDutyAPIToken)
	}
	if cfg.AlertPagerDutyFromEmail != "" {
		t.Fatalf("AlertPagerDutyFromEmail=%q want empty", cfg.AlertPagerDutyFromEmail)
	}
	if cfg.AlertPagerDutyWebhookEnabled {
		t.Fatalf("AlertPagerDutyWebhookEnabled=%v want false", cfg.AlertPagerDutyWebhookEnabled)
	}
	if cfg.AlertPagerDutyWebhookSecret != "" {
		t.Fatalf("AlertPagerDutyWebhookSecret=%q want empty", cfg.AlertPagerDutyWebhookSecret)
	}
	if cfg.AlertPagerDutyTimeoutSec != 5 {
		t.Fatalf("AlertPagerDutyTimeoutSec=%d want 5", cfg.AlertPagerDutyTimeoutSec)
	}
	if cfg.AlertPagerDutyQueueSize != 100 {
		t.Fatalf("AlertPagerDutyQueueSize=%d want 100", cfg.AlertPagerDutyQueueSize)
	}
	if cfg.AlertPagerDutyMinSeverity != "critical" {
		t.Fatalf("AlertPagerDutyMinSeverity=%q want critical", cfg.AlertPagerDutyMinSeverity)
	}
	if cfg.AlertPagerDutyReNotifySec != 1800 {
		t.Fatalf("AlertPagerDutyReNotifySec=%d want 1800", cfg.AlertPagerDutyReNotifySec)
	}
	if cfg.AlertPagerDutyAlertURLBase != "" {
		t.Fatalf("AlertPagerDutyAlertURLBase=%q want empty", cfg.AlertPagerDutyAlertURLBase)
	}
	if cfg.AlertPagerDutyRunbookURL != "" {
		t.Fatalf("AlertPagerDutyRunbookURL=%q want empty", cfg.AlertPagerDutyRunbookURL)
	}
	if cfg.AlertEmailEnabled {
		t.Fatalf("AlertEmailEnabled=%v want false", cfg.AlertEmailEnabled)
	}
	if cfg.AlertEmailSMTPPort != 587 {
		t.Fatalf("AlertEmailSMTPPort=%d want 587", cfg.AlertEmailSMTPPort)
	}
	if !cfg.AlertEmailStartTLS {
		t.Fatalf("AlertEmailStartTLS=%v want true", cfg.AlertEmailStartTLS)
	}
	if cfg.AlertEmailTimeoutSec != 5 {
		t.Fatalf("AlertEmailTimeoutSec=%d want 5", cfg.AlertEmailTimeoutSec)
	}
	if cfg.AlertEmailQueueSize != 100 {
		t.Fatalf("AlertEmailQueueSize=%d want 100", cfg.AlertEmailQueueSize)
	}
	if cfg.AlertEmailMinSeverity != "critical" {
		t.Fatalf("AlertEmailMinSeverity=%q want critical", cfg.AlertEmailMinSeverity)
	}
	if cfg.AlertEmailDigestWindowSec != 30 {
		t.Fatalf("AlertEmailDigestWindowSec=%d want 30", cfg.AlertEmailDigestWindowSec)
	}
	if cfg.AlertEmailDigestMaxItems != 10 {
		t.Fatalf("AlertEmailDigestMaxItems=%d want 10", cfg.AlertEmailDigestMaxItems)
	}
	if cfg.AlertEmailNotifyAcknowledged {
		t.Fatalf("AlertEmailNotifyAcknowledged=%v want false", cfg.AlertEmailNotifyAcknowledged)
	}
	if cfg.AlertEmailNotifyResolved {
		t.Fatalf("AlertEmailNotifyResolved=%v want false", cfg.AlertEmailNotifyResolved)
	}
	if cfg.AlertEmailReNotifySec != 1800 {
		t.Fatalf("AlertEmailReNotifySec=%d want 1800", cfg.AlertEmailReNotifySec)
	}
	if len(cfg.AlertEmailTypeMinSeverity) != 0 {
		t.Fatalf("AlertEmailTypeMinSeverity=%v want empty", cfg.AlertEmailTypeMinSeverity)
	}
	if cfg.AlertEmailMaintenanceUTC != nil {
		t.Fatalf("AlertEmailMaintenanceUTC=%v want nil", cfg.AlertEmailMaintenanceUTC)
	}
	if len(cfg.AlertEmailMaintenanceScheduleUTC) != 0 {
		t.Fatalf("AlertEmailMaintenanceScheduleUTC=%v want empty", cfg.AlertEmailMaintenanceScheduleUTC)
	}
	if len(cfg.AlertEmailMaintenanceCalendarUTC) != 0 {
		t.Fatalf("AlertEmailMaintenanceCalendarUTC=%v want empty", cfg.AlertEmailMaintenanceCalendarUTC)
	}
	if cfg.AlertEmailMaintenanceBypass != "critical" {
		t.Fatalf("AlertEmailMaintenanceBypass=%q want critical", cfg.AlertEmailMaintenanceBypass)
	}
	if cfg.AlertEmailEscalateFromChannel != "" || cfg.AlertEmailEscalateAfterNotifications != 0 || len(cfg.AlertEmailEscalationAlertTypes) != 0 {
		t.Fatalf("unexpected email escalation defaults: %+v", cfg)
	}
}

func TestLoad_CustomPort(t *testing.T) {
	t.Setenv("GRPC_PORT", "60000")
	t.Setenv("METRICS_PORT", "61000")
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_WEBHOOK_ENABLED", "1")
	t.Setenv("ALERT_WEBHOOK_URL", "https://alerts.example.com/hook")
	t.Setenv("ALERT_WEBHOOK_SECRET", "hook-secret")
	t.Setenv("ALERT_WEBHOOK_TIMEOUT_SECONDS", "9")
	t.Setenv("ALERT_WEBHOOK_QUEUE_SIZE", "200")
	t.Setenv("ALERT_WEBHOOK_MIN_SEVERITY", "medium")
	t.Setenv("ALERT_DYNAMIC_CONFIG_CACHE_SECONDS", "45")
	t.Setenv("ALERT_SLACK_ENABLED", "1")
	t.Setenv("ALERT_SLACK_WEBHOOK_URL", "https://hooks.slack.com/services/T/B/X")
	t.Setenv("ALERT_SLACK_CHANNEL", "#alerts")
	t.Setenv("ALERT_SLACK_TIMEOUT_SECONDS", "7")
	t.Setenv("ALERT_SLACK_QUEUE_SIZE", "120")
	t.Setenv("ALERT_SLACK_MIN_SEVERITY", "critical")
	t.Setenv("ALERT_SLACK_DIGEST_WINDOW_SECONDS", "20")
	t.Setenv("ALERT_SLACK_DIGEST_MAX_ITEMS", "5")
	t.Setenv("ALERT_SLACK_NOTIFY_ACKNOWLEDGED", "1")
	t.Setenv("ALERT_SLACK_NOTIFY_RESOLVED", "1")
	t.Setenv("ALERT_SLACK_RENOTIFY_WINDOW_SECONDS", "600")
	t.Setenv("ALERT_SLACK_TYPE_MIN_SEVERITIES", "DVR_OFFLINE=medium,LEASE_CONFLICT_STORM=critical")
	t.Setenv("ALERT_SLACK_MAINTENANCE_WINDOW_UTC", "22:00-07:00")
	t.Setenv("ALERT_SLACK_MAINTENANCE_SCHEDULE_UTC", "mon-fri@21:00-06:00;sat@00:00-23:00")
	t.Setenv("ALERT_SLACK_MAINTENANCE_CALENDAR_UTC", "2026-12-25;2026-12-31..2027-01-01")
	t.Setenv("ALERT_SLACK_MAINTENANCE_ALERT_TYPES", "CONVERSION_FAILED,MEDIA_MISSING")
	t.Setenv("ALERT_SLACK_MAINTENANCE_BYPASS_MIN_SEVERITY", "high")
	t.Setenv("ALERT_SLACK_ESCALATE_FROM_CHANNEL", "webhook")
	t.Setenv("ALERT_SLACK_ESCALATE_AFTER_NOTIFICATIONS", "2")
	t.Setenv("ALERT_SLACK_ESCALATION_ALERT_TYPES", "DVR_OFFLINE")
	t.Setenv("ALERT_PAGERDUTY_ENABLED", "1")
	t.Setenv("ALERT_PAGERDUTY_EVENTS_API_URL", "https://events.pagerduty.com/v2/enqueue")
	t.Setenv("ALERT_PAGERDUTY_API_URL", "https://api.pagerduty.com")
	t.Setenv("ALERT_PAGERDUTY_API_TOKEN", "pd-token")
	t.Setenv("ALERT_PAGERDUTY_FROM_EMAIL", "pagerduty@example.com")
	t.Setenv("ALERT_PAGERDUTY_WEBHOOK_ENABLED", "1")
	t.Setenv("ALERT_PAGERDUTY_WEBHOOK_SECRET", "super-secret")
	t.Setenv("ALERT_PAGERDUTY_ROUTING_KEY", "routing-key")
	t.Setenv("ALERT_PAGERDUTY_TIMEOUT_SECONDS", "6")
	t.Setenv("ALERT_PAGERDUTY_QUEUE_SIZE", "33")
	t.Setenv("ALERT_PAGERDUTY_MIN_SEVERITY", "high")
	t.Setenv("ALERT_PAGERDUTY_RENOTIFY_WINDOW_SECONDS", "1200")
	t.Setenv("ALERT_PAGERDUTY_ALERT_URL_BASE", "https://ops.example.com/system/alerts")
	t.Setenv("ALERT_PAGERDUTY_RUNBOOK_URL", "https://ops.example.com/runbooks/vms")
	t.Setenv("ALERT_EMAIL_ENABLED", "1")
	t.Setenv("ALERT_EMAIL_SMTP_HOST", "smtp.example.com")
	t.Setenv("ALERT_EMAIL_SMTP_PORT", "2525")
	t.Setenv("ALERT_EMAIL_SMTP_USERNAME", "alerts")
	t.Setenv("ALERT_EMAIL_SMTP_PASSWORD", "secret")
	t.Setenv("ALERT_EMAIL_FROM", "alerts@example.com")
	t.Setenv("ALERT_EMAIL_TO", "ops@example.com,sec@example.com")
	t.Setenv("ALERT_EMAIL_SUBJECT_PREFIX", "[VMS]")
	t.Setenv("ALERT_EMAIL_SMTP_STARTTLS", "0")
	t.Setenv("ALERT_EMAIL_TIMEOUT_SECONDS", "11")
	t.Setenv("ALERT_EMAIL_QUEUE_SIZE", "80")
	t.Setenv("ALERT_EMAIL_MIN_SEVERITY", "high")
	t.Setenv("ALERT_EMAIL_DIGEST_WINDOW_SECONDS", "45")
	t.Setenv("ALERT_EMAIL_DIGEST_MAX_ITEMS", "8")
	t.Setenv("ALERT_EMAIL_NOTIFY_ACKNOWLEDGED", "1")
	t.Setenv("ALERT_EMAIL_NOTIFY_RESOLVED", "1")
	t.Setenv("ALERT_EMAIL_RENOTIFY_WINDOW_SECONDS", "900")
	t.Setenv("ALERT_EMAIL_TYPE_MIN_SEVERITIES", "DVR_OFFLINE=high")
	t.Setenv("ALERT_EMAIL_MAINTENANCE_WINDOW_UTC", "01:00-05:00")
	t.Setenv("ALERT_EMAIL_MAINTENANCE_SCHEDULE_UTC", "mon-sun@01:00-05:00")
	t.Setenv("ALERT_EMAIL_MAINTENANCE_CALENDAR_UTC", "2026-12-24T18:00Z..2026-12-26T08:00Z")
	t.Setenv("ALERT_EMAIL_MAINTENANCE_ALERT_TYPES", "CONVERSION_FAILED")
	t.Setenv("ALERT_EMAIL_MAINTENANCE_BYPASS_MIN_SEVERITY", "critical")
	t.Setenv("ALERT_EMAIL_ESCALATE_FROM_CHANNEL", "slack")
	t.Setenv("ALERT_EMAIL_ESCALATE_AFTER_NOTIFICATIONS", "3")
	t.Setenv("ALERT_EMAIL_ESCALATION_ALERT_TYPES", "DVR_OFFLINE,LEASE_CONFLICT_STORM")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err=%v", err)
	}
	if cfg.GRPCPort != 60000 {
		t.Fatalf("GRPCPort=%d, want 60000", cfg.GRPCPort)
	}
	if cfg.MetricsPort != 61000 {
		t.Fatalf("MetricsPort=%d, want 61000", cfg.MetricsPort)
	}
	if !cfg.AlertWebhookEnabled {
		t.Fatalf("AlertWebhookEnabled=%v want true", cfg.AlertWebhookEnabled)
	}
	if cfg.AlertWebhookSecret != "hook-secret" {
		t.Fatalf("AlertWebhookSecret=%q want hook-secret", cfg.AlertWebhookSecret)
	}
	if cfg.AlertWebhookTimeoutSec != 9 {
		t.Fatalf("AlertWebhookTimeoutSec=%d want 9", cfg.AlertWebhookTimeoutSec)
	}
	if cfg.AlertWebhookQueueSize != 200 {
		t.Fatalf("AlertWebhookQueueSize=%d want 200", cfg.AlertWebhookQueueSize)
	}
	if cfg.AlertWebhookMinSeverity != "medium" {
		t.Fatalf("AlertWebhookMinSeverity=%q want medium", cfg.AlertWebhookMinSeverity)
	}
	if cfg.AlertDynamicConfigCacheSec != 45 {
		t.Fatalf("AlertDynamicConfigCacheSec=%d want 45", cfg.AlertDynamicConfigCacheSec)
	}
	if !cfg.AlertSlackEnabled {
		t.Fatalf("AlertSlackEnabled=%v want true", cfg.AlertSlackEnabled)
	}
	if cfg.AlertSlackChannel != "#alerts" {
		t.Fatalf("AlertSlackChannel=%q want #alerts", cfg.AlertSlackChannel)
	}
	if cfg.AlertSlackTimeoutSec != 7 {
		t.Fatalf("AlertSlackTimeoutSec=%d want 7", cfg.AlertSlackTimeoutSec)
	}
	if cfg.AlertSlackQueueSize != 120 {
		t.Fatalf("AlertSlackQueueSize=%d want 120", cfg.AlertSlackQueueSize)
	}
	if cfg.AlertSlackMinSeverity != "critical" {
		t.Fatalf("AlertSlackMinSeverity=%q want critical", cfg.AlertSlackMinSeverity)
	}
	if cfg.AlertSlackDigestWindowSec != 20 {
		t.Fatalf("AlertSlackDigestWindowSec=%d want 20", cfg.AlertSlackDigestWindowSec)
	}
	if cfg.AlertSlackDigestMaxItems != 5 {
		t.Fatalf("AlertSlackDigestMaxItems=%d want 5", cfg.AlertSlackDigestMaxItems)
	}
	if !cfg.AlertSlackNotifyAcknowledged || !cfg.AlertSlackNotifyResolved {
		t.Fatalf("unexpected slack lifecycle config: ack=%v resolved=%v", cfg.AlertSlackNotifyAcknowledged, cfg.AlertSlackNotifyResolved)
	}
	if cfg.AlertSlackReNotifySec != 600 {
		t.Fatalf("AlertSlackReNotifySec=%d want 600", cfg.AlertSlackReNotifySec)
	}
	if cfg.AlertSlackTypeMinSeverity["DVR_OFFLINE"] != "medium" {
		t.Fatalf("AlertSlackTypeMinSeverity=%v", cfg.AlertSlackTypeMinSeverity)
	}
	if cfg.AlertSlackMaintenanceUTC == nil || cfg.AlertSlackMaintenanceUTC.StartMinute != 22*60 || cfg.AlertSlackMaintenanceUTC.EndMinute != 7*60 {
		t.Fatalf("AlertSlackMaintenanceUTC=%v", cfg.AlertSlackMaintenanceUTC)
	}
	if len(cfg.AlertSlackMaintenanceScheduleUTC) != 2 {
		t.Fatalf("AlertSlackMaintenanceScheduleUTC=%v", cfg.AlertSlackMaintenanceScheduleUTC)
	}
	if len(cfg.AlertSlackMaintenanceCalendarUTC) != 2 {
		t.Fatalf("AlertSlackMaintenanceCalendarUTC=%v", cfg.AlertSlackMaintenanceCalendarUTC)
	}
	if _, ok := cfg.AlertSlackMaintenanceType["CONVERSION_FAILED"]; !ok {
		t.Fatalf("AlertSlackMaintenanceType=%v", cfg.AlertSlackMaintenanceType)
	}
	if cfg.AlertSlackMaintenanceBypass != "high" {
		t.Fatalf("AlertSlackMaintenanceBypass=%q want high", cfg.AlertSlackMaintenanceBypass)
	}
	if cfg.AlertSlackEscalateFromChannel != "webhook" || cfg.AlertSlackEscalateAfterNotifications != 2 {
		t.Fatalf("unexpected slack escalation config: %+v", cfg)
	}
	if _, ok := cfg.AlertSlackEscalationAlertTypes["DVR_OFFLINE"]; !ok {
		t.Fatalf("AlertSlackEscalationAlertTypes=%v", cfg.AlertSlackEscalationAlertTypes)
	}
	if !cfg.AlertPagerDutyEnabled {
		t.Fatalf("AlertPagerDutyEnabled=%v want true", cfg.AlertPagerDutyEnabled)
	}
	if cfg.AlertPagerDutyEventsAPIURL != "https://events.pagerduty.com/v2/enqueue" {
		t.Fatalf("AlertPagerDutyEventsAPIURL=%q", cfg.AlertPagerDutyEventsAPIURL)
	}
	if cfg.AlertPagerDutyAPIURL != "https://api.pagerduty.com" {
		t.Fatalf("AlertPagerDutyAPIURL=%q", cfg.AlertPagerDutyAPIURL)
	}
	if cfg.AlertPagerDutyAPIToken != "pd-token" {
		t.Fatalf("AlertPagerDutyAPIToken=%q", cfg.AlertPagerDutyAPIToken)
	}
	if cfg.AlertPagerDutyFromEmail != "pagerduty@example.com" {
		t.Fatalf("AlertPagerDutyFromEmail=%q", cfg.AlertPagerDutyFromEmail)
	}
	if !cfg.AlertPagerDutyWebhookEnabled {
		t.Fatalf("AlertPagerDutyWebhookEnabled=%v want true", cfg.AlertPagerDutyWebhookEnabled)
	}
	if cfg.AlertPagerDutyWebhookSecret != "super-secret" {
		t.Fatalf("AlertPagerDutyWebhookSecret=%q", cfg.AlertPagerDutyWebhookSecret)
	}
	if cfg.AlertPagerDutyRoutingKey != "routing-key" {
		t.Fatalf("AlertPagerDutyRoutingKey=%q", cfg.AlertPagerDutyRoutingKey)
	}
	if cfg.AlertPagerDutyTimeoutSec != 6 {
		t.Fatalf("AlertPagerDutyTimeoutSec=%d want 6", cfg.AlertPagerDutyTimeoutSec)
	}
	if cfg.AlertPagerDutyQueueSize != 33 {
		t.Fatalf("AlertPagerDutyQueueSize=%d want 33", cfg.AlertPagerDutyQueueSize)
	}
	if cfg.AlertPagerDutyMinSeverity != "high" {
		t.Fatalf("AlertPagerDutyMinSeverity=%q want high", cfg.AlertPagerDutyMinSeverity)
	}
	if cfg.AlertPagerDutyReNotifySec != 1200 {
		t.Fatalf("AlertPagerDutyReNotifySec=%d want 1200", cfg.AlertPagerDutyReNotifySec)
	}
	if cfg.AlertPagerDutyAlertURLBase != "https://ops.example.com/system/alerts" {
		t.Fatalf("AlertPagerDutyAlertURLBase=%q", cfg.AlertPagerDutyAlertURLBase)
	}
	if cfg.AlertPagerDutyRunbookURL != "https://ops.example.com/runbooks/vms" {
		t.Fatalf("AlertPagerDutyRunbookURL=%q", cfg.AlertPagerDutyRunbookURL)
	}
	if !cfg.AlertEmailEnabled {
		t.Fatalf("AlertEmailEnabled=%v want true", cfg.AlertEmailEnabled)
	}
	if cfg.AlertEmailSMTPHost != "smtp.example.com" {
		t.Fatalf("AlertEmailSMTPHost=%q", cfg.AlertEmailSMTPHost)
	}
	if cfg.AlertEmailSMTPPort != 2525 {
		t.Fatalf("AlertEmailSMTPPort=%d want 2525", cfg.AlertEmailSMTPPort)
	}
	if cfg.AlertEmailFrom != "alerts@example.com" {
		t.Fatalf("AlertEmailFrom=%q", cfg.AlertEmailFrom)
	}
	if cfg.AlertEmailTo != "ops@example.com,sec@example.com" {
		t.Fatalf("AlertEmailTo=%q", cfg.AlertEmailTo)
	}
	if cfg.AlertEmailSubjectPrefix != "[VMS]" {
		t.Fatalf("AlertEmailSubjectPrefix=%q", cfg.AlertEmailSubjectPrefix)
	}
	if cfg.AlertEmailStartTLS {
		t.Fatalf("AlertEmailStartTLS=%v want false", cfg.AlertEmailStartTLS)
	}
	if cfg.AlertEmailTimeoutSec != 11 {
		t.Fatalf("AlertEmailTimeoutSec=%d want 11", cfg.AlertEmailTimeoutSec)
	}
	if cfg.AlertEmailQueueSize != 80 {
		t.Fatalf("AlertEmailQueueSize=%d want 80", cfg.AlertEmailQueueSize)
	}
	if cfg.AlertEmailMinSeverity != "high" {
		t.Fatalf("AlertEmailMinSeverity=%q want high", cfg.AlertEmailMinSeverity)
	}
	if cfg.AlertEmailDigestWindowSec != 45 {
		t.Fatalf("AlertEmailDigestWindowSec=%d want 45", cfg.AlertEmailDigestWindowSec)
	}
	if cfg.AlertEmailDigestMaxItems != 8 {
		t.Fatalf("AlertEmailDigestMaxItems=%d want 8", cfg.AlertEmailDigestMaxItems)
	}
	if !cfg.AlertEmailNotifyAcknowledged || !cfg.AlertEmailNotifyResolved {
		t.Fatalf("unexpected email lifecycle config: ack=%v resolved=%v", cfg.AlertEmailNotifyAcknowledged, cfg.AlertEmailNotifyResolved)
	}
	if cfg.AlertEmailReNotifySec != 900 {
		t.Fatalf("AlertEmailReNotifySec=%d want 900", cfg.AlertEmailReNotifySec)
	}
	if cfg.AlertEmailTypeMinSeverity["DVR_OFFLINE"] != "high" {
		t.Fatalf("AlertEmailTypeMinSeverity=%v", cfg.AlertEmailTypeMinSeverity)
	}
	if cfg.AlertEmailMaintenanceUTC == nil || cfg.AlertEmailMaintenanceUTC.StartMinute != 60 || cfg.AlertEmailMaintenanceUTC.EndMinute != 5*60 {
		t.Fatalf("AlertEmailMaintenanceUTC=%v", cfg.AlertEmailMaintenanceUTC)
	}
	if len(cfg.AlertEmailMaintenanceScheduleUTC) != 1 {
		t.Fatalf("AlertEmailMaintenanceScheduleUTC=%v", cfg.AlertEmailMaintenanceScheduleUTC)
	}
	if len(cfg.AlertEmailMaintenanceCalendarUTC) != 1 {
		t.Fatalf("AlertEmailMaintenanceCalendarUTC=%v", cfg.AlertEmailMaintenanceCalendarUTC)
	}
	if _, ok := cfg.AlertEmailMaintenanceType["CONVERSION_FAILED"]; !ok {
		t.Fatalf("AlertEmailMaintenanceType=%v", cfg.AlertEmailMaintenanceType)
	}
	if cfg.AlertEmailMaintenanceBypass != "critical" {
		t.Fatalf("AlertEmailMaintenanceBypass=%q want critical", cfg.AlertEmailMaintenanceBypass)
	}
	if cfg.AlertEmailEscalateFromChannel != "slack" || cfg.AlertEmailEscalateAfterNotifications != 3 {
		t.Fatalf("unexpected email escalation config: %+v", cfg)
	}
	if _, ok := cfg.AlertEmailEscalationAlertTypes["LEASE_CONFLICT_STORM"]; !ok {
		t.Fatalf("AlertEmailEscalationAlertTypes=%v", cfg.AlertEmailEscalationAlertTypes)
	}
}

func TestLoad_MissingMySQLDSN(t *testing.T) {
	t.Setenv("MYSQL_DSN", "")
	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsSameGRPCAndMetricsPort(t *testing.T) {
	t.Setenv("GRPC_PORT", "50051")
	t.Setenv("METRICS_PORT", "50051")
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingWebhookURLWhenEnabled(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_WEBHOOK_ENABLED", "1")
	t.Setenv("ALERT_WEBHOOK_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidWebhookMinSeverity(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_WEBHOOK_MIN_SEVERITY", "urgent")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingSlackWebhookURLWhenEnabled(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_SLACK_ENABLED", "1")
	t.Setenv("ALERT_SLACK_WEBHOOK_URL", "")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidSlackMinSeverity(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_SLACK_MIN_SEVERITY", "urgent")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidSlackDigestMaxItems(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_SLACK_DIGEST_MAX_ITEMS", "0")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingEmailSMTPHostWhenEnabled(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_ENABLED", "1")
	t.Setenv("ALERT_EMAIL_SMTP_HOST", "")
	t.Setenv("ALERT_EMAIL_FROM", "alerts@example.com")
	t.Setenv("ALERT_EMAIL_TO", "ops@example.com")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingPagerDutyRoutingKeyWhenEnabled(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_ENABLED", "1")
	t.Setenv("ALERT_PAGERDUTY_ROUTING_KEY", "")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidPagerDutyMinSeverity(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_MIN_SEVERITY", "urgent")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidPagerDutyAlertURLBase(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_ALERT_URL_BASE", "/system/alerts")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsPagerDutyWebhookWithoutToken(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_ENABLED", "1")
	t.Setenv("ALERT_PAGERDUTY_ROUTING_KEY", "routing-key")
	t.Setenv("ALERT_PAGERDUTY_WEBHOOK_ENABLED", "1")
	t.Setenv("ALERT_PAGERDUTY_WEBHOOK_SECRET", "secret")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidPagerDutyAPIURL(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_API_URL", "/api")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidPagerDutyFromEmail(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_API_TOKEN", "token")
	t.Setenv("ALERT_PAGERDUTY_FROM_EMAIL", "not-an-email")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidPagerDutyRunbookURL(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_PAGERDUTY_RUNBOOK_URL", "runbook-local")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingEmailFromWhenEnabled(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_ENABLED", "1")
	t.Setenv("ALERT_EMAIL_SMTP_HOST", "smtp.example.com")
	t.Setenv("ALERT_EMAIL_FROM", "")
	t.Setenv("ALERT_EMAIL_TO", "ops@example.com")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingEmailToWhenEnabled(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_ENABLED", "1")
	t.Setenv("ALERT_EMAIL_SMTP_HOST", "smtp.example.com")
	t.Setenv("ALERT_EMAIL_FROM", "alerts@example.com")
	t.Setenv("ALERT_EMAIL_TO", "")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsMissingEmailUsernameWhenPasswordSet(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_SMTP_PASSWORD", "secret")
	t.Setenv("ALERT_EMAIL_SMTP_USERNAME", "")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidEmailMinSeverity(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_MIN_SEVERITY", "urgent")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidEmailDigestMaxItems(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_DIGEST_MAX_ITEMS", "0")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidSlackMaintenanceSchedule(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_SLACK_MAINTENANCE_SCHEDULE_UTC", "weekday@22:00-07:00")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidSlackMaintenanceCalendar(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_SLACK_MAINTENANCE_CALENDAR_UTC", "2026-12-26T08:00Z..2026-12-24T18:00Z")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestLoad_RejectsInvalidEmailEscalationChannel(t *testing.T) {
	t.Setenv("MYSQL_DSN", "user:pass@tcp(localhost:3306)/vms?parseTime=true")
	t.Setenv("ALERT_EMAIL_ESCALATE_FROM_CHANNEL", "pager")

	_, err := Load()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
