package config

import (
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type DailyWindow struct {
	StartMinute int
	EndMinute   int
}

type WeeklyWindow struct {
	Days        map[time.Weekday]struct{}
	StartMinute int
	EndMinute   int
}

type CalendarWindow struct {
	Start time.Time
	End   time.Time
}

type Config struct {
	GRPCPort                             int
	MetricsPort                          int
	MySQLDSN                             string
	SSOClientSecretActiveKeyID           string
	SSOClientSecretKeys                  string
	AlertWebhookEnabled                  bool
	AlertWebhookURL                      string
	AlertWebhookBearerToken              string
	AlertWebhookSecret                   string
	AlertWebhookTimeoutSec               int
	AlertWebhookQueueSize                int
	AlertWebhookMinSeverity              domainsystem.AlertSeverity
	AlertDynamicConfigCacheSec           int
	AlertSlackEnabled                    bool
	AlertSlackWebhookURL                 string
	AlertSlackChannel                    string
	AlertSlackTimeoutSec                 int
	AlertSlackQueueSize                  int
	AlertSlackMinSeverity                domainsystem.AlertSeverity
	AlertSlackDigestWindowSec            int
	AlertSlackDigestMaxItems             int
	AlertSlackNotifyAcknowledged         bool
	AlertSlackNotifyResolved             bool
	AlertSlackReNotifySec                int
	AlertSlackTypeMinSeverity            map[string]domainsystem.AlertSeverity
	AlertSlackMaintenanceUTC             *DailyWindow
	AlertSlackMaintenanceScheduleUTC     []WeeklyWindow
	AlertSlackMaintenanceCalendarUTC     []CalendarWindow
	AlertSlackMaintenanceType            map[string]struct{}
	AlertSlackMaintenanceBypass          domainsystem.AlertSeverity
	AlertSlackEscalateFromChannel        string
	AlertSlackEscalateAfterNotifications int
	AlertSlackEscalationAlertTypes       map[string]struct{}
	AlertPagerDutyEnabled                bool
	AlertPagerDutyEventsAPIURL           string
	AlertPagerDutyAPIURL                 string
	AlertPagerDutyAPIToken               string
	AlertPagerDutyFromEmail              string
	AlertPagerDutyWebhookEnabled         bool
	AlertPagerDutyWebhookSecret          string
	AlertPagerDutyRoutingKey             string
	AlertPagerDutyTimeoutSec             int
	AlertPagerDutyQueueSize              int
	AlertPagerDutyMinSeverity            domainsystem.AlertSeverity
	AlertPagerDutyReNotifySec            int
	AlertPagerDutyAlertURLBase           string
	AlertPagerDutyRunbookURL             string
	AlertEmailEnabled                    bool
	AlertEmailSMTPHost                   string
	AlertEmailSMTPPort                   int
	AlertEmailSMTPUsername               string
	AlertEmailSMTPPassword               string
	AlertEmailFrom                       string
	AlertEmailTo                         string
	AlertEmailSubjectPrefix              string
	AlertEmailStartTLS                   bool
	AlertEmailTimeoutSec                 int
	AlertEmailQueueSize                  int
	AlertEmailMinSeverity                domainsystem.AlertSeverity
	AlertEmailDigestWindowSec            int
	AlertEmailDigestMaxItems             int
	AlertEmailNotifyAcknowledged         bool
	AlertEmailNotifyResolved             bool
	AlertEmailReNotifySec                int
	AlertEmailTypeMinSeverity            map[string]domainsystem.AlertSeverity
	AlertEmailMaintenanceUTC             *DailyWindow
	AlertEmailMaintenanceScheduleUTC     []WeeklyWindow
	AlertEmailMaintenanceCalendarUTC     []CalendarWindow
	AlertEmailMaintenanceType            map[string]struct{}
	AlertEmailMaintenanceBypass          domainsystem.AlertSeverity
	AlertEmailEscalateFromChannel        string
	AlertEmailEscalateAfterNotifications int
	AlertEmailEscalationAlertTypes       map[string]struct{}
}

func Load() (Config, error) {
	var cfg Config

	cfg.GRPCPort = getEnvInt("GRPC_PORT", 50051)
	cfg.MetricsPort = getEnvInt("METRICS_PORT", 9101)
	cfg.MySQLDSN = os.Getenv("MYSQL_DSN")
	cfg.SSOClientSecretActiveKeyID = os.Getenv("SSO_CLIENT_SECRET_ACTIVE_KEY_ID")
	cfg.SSOClientSecretKeys = os.Getenv("SSO_CLIENT_SECRET_KEYS")
	cfg.AlertWebhookEnabled = getEnvBool("ALERT_WEBHOOK_ENABLED", false)
	cfg.AlertWebhookURL = os.Getenv("ALERT_WEBHOOK_URL")
	cfg.AlertWebhookBearerToken = os.Getenv("ALERT_WEBHOOK_BEARER_TOKEN")
	cfg.AlertWebhookSecret = strings.TrimSpace(os.Getenv("ALERT_WEBHOOK_SECRET"))
	cfg.AlertWebhookTimeoutSec = getEnvInt("ALERT_WEBHOOK_TIMEOUT_SECONDS", 5)
	cfg.AlertWebhookQueueSize = getEnvInt("ALERT_WEBHOOK_QUEUE_SIZE", 100)
	cfg.AlertWebhookMinSeverity = getEnvSeverity("ALERT_WEBHOOK_MIN_SEVERITY", domainsystem.AlertSeverityLow)
	cfg.AlertDynamicConfigCacheSec = getEnvInt("ALERT_DYNAMIC_CONFIG_CACHE_SECONDS", 30)
	cfg.AlertSlackEnabled = getEnvBool("ALERT_SLACK_ENABLED", false)
	cfg.AlertSlackWebhookURL = os.Getenv("ALERT_SLACK_WEBHOOK_URL")
	cfg.AlertSlackChannel = os.Getenv("ALERT_SLACK_CHANNEL")
	cfg.AlertSlackTimeoutSec = getEnvInt("ALERT_SLACK_TIMEOUT_SECONDS", 5)
	cfg.AlertSlackQueueSize = getEnvInt("ALERT_SLACK_QUEUE_SIZE", 100)
	cfg.AlertSlackMinSeverity = getEnvSeverity("ALERT_SLACK_MIN_SEVERITY", domainsystem.AlertSeverityHigh)
	cfg.AlertSlackDigestWindowSec = getEnvInt("ALERT_SLACK_DIGEST_WINDOW_SECONDS", 15)
	cfg.AlertSlackDigestMaxItems = getEnvInt("ALERT_SLACK_DIGEST_MAX_ITEMS", 10)
	cfg.AlertSlackNotifyAcknowledged = getEnvBool("ALERT_SLACK_NOTIFY_ACKNOWLEDGED", false)
	cfg.AlertSlackNotifyResolved = getEnvBool("ALERT_SLACK_NOTIFY_RESOLVED", false)
	cfg.AlertSlackReNotifySec = getEnvInt("ALERT_SLACK_RENOTIFY_WINDOW_SECONDS", 900)
	cfg.AlertSlackTypeMinSeverity = getEnvSeverityMap("ALERT_SLACK_TYPE_MIN_SEVERITIES")
	cfg.AlertSlackMaintenanceUTC = getEnvDailyWindow("ALERT_SLACK_MAINTENANCE_WINDOW_UTC")
	cfg.AlertSlackMaintenanceScheduleUTC = getEnvWeeklyWindows("ALERT_SLACK_MAINTENANCE_SCHEDULE_UTC")
	cfg.AlertSlackMaintenanceCalendarUTC = getEnvCalendarWindows("ALERT_SLACK_MAINTENANCE_CALENDAR_UTC")
	cfg.AlertSlackMaintenanceType = getEnvStringSet("ALERT_SLACK_MAINTENANCE_ALERT_TYPES")
	cfg.AlertSlackMaintenanceBypass = getEnvSeverity("ALERT_SLACK_MAINTENANCE_BYPASS_MIN_SEVERITY", domainsystem.AlertSeverityCritical)
	cfg.AlertSlackEscalateFromChannel = strings.TrimSpace(strings.ToLower(os.Getenv("ALERT_SLACK_ESCALATE_FROM_CHANNEL")))
	cfg.AlertSlackEscalateAfterNotifications = getEnvInt("ALERT_SLACK_ESCALATE_AFTER_NOTIFICATIONS", 0)
	cfg.AlertSlackEscalationAlertTypes = getEnvStringSet("ALERT_SLACK_ESCALATION_ALERT_TYPES")
	cfg.AlertPagerDutyEnabled = getEnvBool("ALERT_PAGERDUTY_ENABLED", false)
	cfg.AlertPagerDutyEventsAPIURL = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_EVENTS_API_URL"))
	cfg.AlertPagerDutyAPIURL = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_API_URL"))
	cfg.AlertPagerDutyAPIToken = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_API_TOKEN"))
	cfg.AlertPagerDutyFromEmail = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_FROM_EMAIL"))
	cfg.AlertPagerDutyWebhookEnabled = getEnvBool("ALERT_PAGERDUTY_WEBHOOK_ENABLED", false)
	cfg.AlertPagerDutyWebhookSecret = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_WEBHOOK_SECRET"))
	cfg.AlertPagerDutyRoutingKey = os.Getenv("ALERT_PAGERDUTY_ROUTING_KEY")
	cfg.AlertPagerDutyTimeoutSec = getEnvInt("ALERT_PAGERDUTY_TIMEOUT_SECONDS", 5)
	cfg.AlertPagerDutyQueueSize = getEnvInt("ALERT_PAGERDUTY_QUEUE_SIZE", 100)
	cfg.AlertPagerDutyMinSeverity = getEnvSeverity("ALERT_PAGERDUTY_MIN_SEVERITY", domainsystem.AlertSeverityCritical)
	cfg.AlertPagerDutyReNotifySec = getEnvInt("ALERT_PAGERDUTY_RENOTIFY_WINDOW_SECONDS", 1800)
	cfg.AlertPagerDutyAlertURLBase = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_ALERT_URL_BASE"))
	cfg.AlertPagerDutyRunbookURL = strings.TrimSpace(os.Getenv("ALERT_PAGERDUTY_RUNBOOK_URL"))
	cfg.AlertEmailEnabled = getEnvBool("ALERT_EMAIL_ENABLED", false)
	cfg.AlertEmailSMTPHost = os.Getenv("ALERT_EMAIL_SMTP_HOST")
	cfg.AlertEmailSMTPPort = getEnvInt("ALERT_EMAIL_SMTP_PORT", 587)
	cfg.AlertEmailSMTPUsername = os.Getenv("ALERT_EMAIL_SMTP_USERNAME")
	cfg.AlertEmailSMTPPassword = os.Getenv("ALERT_EMAIL_SMTP_PASSWORD")
	cfg.AlertEmailFrom = os.Getenv("ALERT_EMAIL_FROM")
	cfg.AlertEmailTo = os.Getenv("ALERT_EMAIL_TO")
	cfg.AlertEmailSubjectPrefix = os.Getenv("ALERT_EMAIL_SUBJECT_PREFIX")
	cfg.AlertEmailStartTLS = getEnvBool("ALERT_EMAIL_SMTP_STARTTLS", true)
	cfg.AlertEmailTimeoutSec = getEnvInt("ALERT_EMAIL_TIMEOUT_SECONDS", 5)
	cfg.AlertEmailQueueSize = getEnvInt("ALERT_EMAIL_QUEUE_SIZE", 100)
	cfg.AlertEmailMinSeverity = getEnvSeverity("ALERT_EMAIL_MIN_SEVERITY", domainsystem.AlertSeverityCritical)
	cfg.AlertEmailDigestWindowSec = getEnvInt("ALERT_EMAIL_DIGEST_WINDOW_SECONDS", 30)
	cfg.AlertEmailDigestMaxItems = getEnvInt("ALERT_EMAIL_DIGEST_MAX_ITEMS", 10)
	cfg.AlertEmailNotifyAcknowledged = getEnvBool("ALERT_EMAIL_NOTIFY_ACKNOWLEDGED", false)
	cfg.AlertEmailNotifyResolved = getEnvBool("ALERT_EMAIL_NOTIFY_RESOLVED", false)
	cfg.AlertEmailReNotifySec = getEnvInt("ALERT_EMAIL_RENOTIFY_WINDOW_SECONDS", 1800)
	cfg.AlertEmailTypeMinSeverity = getEnvSeverityMap("ALERT_EMAIL_TYPE_MIN_SEVERITIES")
	cfg.AlertEmailMaintenanceUTC = getEnvDailyWindow("ALERT_EMAIL_MAINTENANCE_WINDOW_UTC")
	cfg.AlertEmailMaintenanceScheduleUTC = getEnvWeeklyWindows("ALERT_EMAIL_MAINTENANCE_SCHEDULE_UTC")
	cfg.AlertEmailMaintenanceCalendarUTC = getEnvCalendarWindows("ALERT_EMAIL_MAINTENANCE_CALENDAR_UTC")
	cfg.AlertEmailMaintenanceType = getEnvStringSet("ALERT_EMAIL_MAINTENANCE_ALERT_TYPES")
	cfg.AlertEmailMaintenanceBypass = getEnvSeverity("ALERT_EMAIL_MAINTENANCE_BYPASS_MIN_SEVERITY", domainsystem.AlertSeverityCritical)
	cfg.AlertEmailEscalateFromChannel = strings.TrimSpace(strings.ToLower(os.Getenv("ALERT_EMAIL_ESCALATE_FROM_CHANNEL")))
	cfg.AlertEmailEscalateAfterNotifications = getEnvInt("ALERT_EMAIL_ESCALATE_AFTER_NOTIFICATIONS", 0)
	cfg.AlertEmailEscalationAlertTypes = getEnvStringSet("ALERT_EMAIL_ESCALATION_ALERT_TYPES")
	if cfg.MySQLDSN == "" {
		return Config{}, fmt.Errorf("missing env MYSQL_DSN")
	}
	if cfg.MetricsPort == cfg.GRPCPort {
		return Config{}, fmt.Errorf("METRICS_PORT must be different from GRPC_PORT")
	}
	if cfg.AlertWebhookEnabled && cfg.AlertWebhookURL == "" {
		return Config{}, fmt.Errorf("missing env ALERT_WEBHOOK_URL")
	}
	if cfg.AlertSlackEnabled && cfg.AlertSlackWebhookURL == "" {
		return Config{}, fmt.Errorf("missing env ALERT_SLACK_WEBHOOK_URL")
	}
	if !cfg.AlertWebhookMinSeverity.IsValid() {
		return Config{}, fmt.Errorf("invalid env ALERT_WEBHOOK_MIN_SEVERITY")
	}
	if cfg.AlertDynamicConfigCacheSec < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_DYNAMIC_CONFIG_CACHE_SECONDS")
	}
	if !cfg.AlertSlackMinSeverity.IsValid() {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_MIN_SEVERITY")
	}
	if cfg.AlertSlackDigestWindowSec < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_DIGEST_WINDOW_SECONDS")
	}
	if cfg.AlertSlackDigestMaxItems < 1 {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_DIGEST_MAX_ITEMS")
	}
	if cfg.AlertSlackReNotifySec < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_RENOTIFY_WINDOW_SECONDS")
	}
	if cfg.AlertSlackTypeMinSeverity == nil && strings.TrimSpace(os.Getenv("ALERT_SLACK_TYPE_MIN_SEVERITIES")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_TYPE_MIN_SEVERITIES")
	}
	if cfg.AlertSlackMaintenanceUTC == nil && strings.TrimSpace(os.Getenv("ALERT_SLACK_MAINTENANCE_WINDOW_UTC")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_MAINTENANCE_WINDOW_UTC")
	}
	if len(cfg.AlertSlackMaintenanceScheduleUTC) == 0 && strings.TrimSpace(os.Getenv("ALERT_SLACK_MAINTENANCE_SCHEDULE_UTC")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_MAINTENANCE_SCHEDULE_UTC")
	}
	if len(cfg.AlertSlackMaintenanceCalendarUTC) == 0 && strings.TrimSpace(os.Getenv("ALERT_SLACK_MAINTENANCE_CALENDAR_UTC")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_MAINTENANCE_CALENDAR_UTC")
	}
	if !cfg.AlertSlackMaintenanceBypass.IsValid() {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_MAINTENANCE_BYPASS_MIN_SEVERITY")
	}
	if cfg.AlertSlackEscalateAfterNotifications < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_ESCALATE_AFTER_NOTIFICATIONS")
	}
	if cfg.AlertSlackEscalateFromChannel != "" && !isValidAlertChannel(cfg.AlertSlackEscalateFromChannel) {
		return Config{}, fmt.Errorf("invalid env ALERT_SLACK_ESCALATE_FROM_CHANNEL")
	}
	if cfg.AlertPagerDutyEnabled && strings.TrimSpace(cfg.AlertPagerDutyRoutingKey) == "" {
		return Config{}, fmt.Errorf("missing env ALERT_PAGERDUTY_ROUTING_KEY")
	}
	if cfg.AlertPagerDutyWebhookEnabled && !cfg.AlertPagerDutyEnabled {
		return Config{}, fmt.Errorf("ALERT_PAGERDUTY_WEBHOOK_ENABLED requires ALERT_PAGERDUTY_ENABLED=true")
	}
	if cfg.AlertPagerDutyWebhookEnabled && cfg.AlertPagerDutyAPIToken == "" {
		return Config{}, fmt.Errorf("missing env ALERT_PAGERDUTY_API_TOKEN")
	}
	if cfg.AlertPagerDutyWebhookEnabled && cfg.AlertPagerDutyWebhookSecret == "" {
		return Config{}, fmt.Errorf("missing env ALERT_PAGERDUTY_WEBHOOK_SECRET")
	}
	if cfg.AlertPagerDutyFromEmail != "" && cfg.AlertPagerDutyAPIToken == "" {
		return Config{}, fmt.Errorf("ALERT_PAGERDUTY_FROM_EMAIL requires ALERT_PAGERDUTY_API_TOKEN")
	}
	if !cfg.AlertPagerDutyMinSeverity.IsValid() {
		return Config{}, fmt.Errorf("invalid env ALERT_PAGERDUTY_MIN_SEVERITY")
	}
	if cfg.AlertPagerDutyReNotifySec < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_PAGERDUTY_RENOTIFY_WINDOW_SECONDS")
	}
	if cfg.AlertPagerDutyAlertURLBase != "" {
		parsed, err := url.Parse(cfg.AlertPagerDutyAlertURLBase)
		if err != nil || !parsed.IsAbs() {
			return Config{}, fmt.Errorf("invalid env ALERT_PAGERDUTY_ALERT_URL_BASE")
		}
	}
	if cfg.AlertPagerDutyAPIURL != "" {
		parsed, err := url.Parse(cfg.AlertPagerDutyAPIURL)
		if err != nil || !parsed.IsAbs() {
			return Config{}, fmt.Errorf("invalid env ALERT_PAGERDUTY_API_URL")
		}
	}
	if cfg.AlertPagerDutyRunbookURL != "" {
		parsed, err := url.Parse(cfg.AlertPagerDutyRunbookURL)
		if err != nil || !parsed.IsAbs() {
			return Config{}, fmt.Errorf("invalid env ALERT_PAGERDUTY_RUNBOOK_URL")
		}
	}
	if cfg.AlertPagerDutyFromEmail != "" {
		if _, err := mail.ParseAddress(cfg.AlertPagerDutyFromEmail); err != nil {
			return Config{}, fmt.Errorf("invalid env ALERT_PAGERDUTY_FROM_EMAIL")
		}
	}
	if cfg.AlertEmailEnabled && cfg.AlertEmailSMTPHost == "" {
		return Config{}, fmt.Errorf("missing env ALERT_EMAIL_SMTP_HOST")
	}
	if cfg.AlertEmailEnabled && cfg.AlertEmailFrom == "" {
		return Config{}, fmt.Errorf("missing env ALERT_EMAIL_FROM")
	}
	if cfg.AlertEmailEnabled && cfg.AlertEmailTo == "" {
		return Config{}, fmt.Errorf("missing env ALERT_EMAIL_TO")
	}
	if cfg.AlertEmailSMTPPassword != "" && cfg.AlertEmailSMTPUsername == "" {
		return Config{}, fmt.Errorf("missing env ALERT_EMAIL_SMTP_USERNAME")
	}
	if !cfg.AlertEmailMinSeverity.IsValid() {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_MIN_SEVERITY")
	}
	if cfg.AlertEmailDigestWindowSec < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_DIGEST_WINDOW_SECONDS")
	}
	if cfg.AlertEmailDigestMaxItems < 1 {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_DIGEST_MAX_ITEMS")
	}
	if cfg.AlertEmailReNotifySec < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_RENOTIFY_WINDOW_SECONDS")
	}
	if cfg.AlertEmailTypeMinSeverity == nil && strings.TrimSpace(os.Getenv("ALERT_EMAIL_TYPE_MIN_SEVERITIES")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_TYPE_MIN_SEVERITIES")
	}
	if cfg.AlertEmailMaintenanceUTC == nil && strings.TrimSpace(os.Getenv("ALERT_EMAIL_MAINTENANCE_WINDOW_UTC")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_MAINTENANCE_WINDOW_UTC")
	}
	if len(cfg.AlertEmailMaintenanceScheduleUTC) == 0 && strings.TrimSpace(os.Getenv("ALERT_EMAIL_MAINTENANCE_SCHEDULE_UTC")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_MAINTENANCE_SCHEDULE_UTC")
	}
	if len(cfg.AlertEmailMaintenanceCalendarUTC) == 0 && strings.TrimSpace(os.Getenv("ALERT_EMAIL_MAINTENANCE_CALENDAR_UTC")) != "" {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_MAINTENANCE_CALENDAR_UTC")
	}
	if !cfg.AlertEmailMaintenanceBypass.IsValid() {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_MAINTENANCE_BYPASS_MIN_SEVERITY")
	}
	if cfg.AlertEmailEscalateAfterNotifications < 0 {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_ESCALATE_AFTER_NOTIFICATIONS")
	}
	if cfg.AlertEmailEscalateFromChannel != "" && !isValidAlertChannel(cfg.AlertEmailEscalateFromChannel) {
		return Config{}, fmt.Errorf("invalid env ALERT_EMAIL_ESCALATE_FROM_CHANNEL")
	}

	return cfg, nil
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	switch value {
	case "1", "true", "TRUE", "yes", "YES", "y", "Y":
		return true
	case "0", "false", "FALSE", "no", "NO", "n", "N":
		return false
	default:
		return fallback
	}
}

func getEnvSeverity(key string, fallback domainsystem.AlertSeverity) domainsystem.AlertSeverity {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	severity := domainsystem.AlertSeverity(value)
	if !severity.IsValid() {
		return domainsystem.AlertSeverity("")
	}
	return severity
}

func getEnvSeverityMap(key string) map[string]domainsystem.AlertSeverity {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return map[string]domainsystem.AlertSeverity{}
	}

	items := map[string]domainsystem.AlertSeverity{}
	for _, part := range strings.Split(value, ",") {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 {
			return nil
		}
		alertType := strings.ToUpper(strings.TrimSpace(pair[0]))
		if alertType == "" {
			return nil
		}
		severity := domainsystem.AlertSeverity(strings.ToLower(strings.TrimSpace(pair[1])))
		if !severity.IsValid() {
			return nil
		}
		items[alertType] = severity
	}
	return items
}

func getEnvStringSet(key string) map[string]struct{} {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return map[string]struct{}{}
	}

	items := map[string]struct{}{}
	for _, part := range strings.Split(value, ",") {
		item := strings.ToUpper(strings.TrimSpace(part))
		if item == "" {
			continue
		}
		items[item] = struct{}{}
	}
	return items
}

func getEnvDailyWindow(key string) *DailyWindow {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil
	}
	return getEnvDailyWindowValue(value)
}

func getEnvDailyWindowValue(value string) *DailyWindow {
	parts := strings.SplitN(value, "-", 2)
	if len(parts) != 2 {
		return nil
	}
	start, err := parseClock(parts[0])
	if err != nil {
		return nil
	}
	end, err := parseClock(parts[1])
	if err != nil {
		return nil
	}
	if start == end {
		return nil
	}
	return &DailyWindow{StartMinute: start, EndMinute: end}
}

func getEnvWeeklyWindows(key string) []WeeklyWindow {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil
	}

	segments := strings.Split(value, ";")
	items := make([]WeeklyWindow, 0, len(segments))
	for _, segment := range segments {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		parts := strings.SplitN(segment, "@", 2)
		if len(parts) != 2 {
			return nil
		}
		days, err := parseWeekdays(parts[0])
		if err != nil {
			return nil
		}
		window := getEnvDailyWindowValue(parts[1])
		if window == nil {
			return nil
		}
		items = append(items, WeeklyWindow{
			Days:        days,
			StartMinute: window.StartMinute,
			EndMinute:   window.EndMinute,
		})
	}
	if len(items) == 0 {
		return nil
	}
	return items
}

func getEnvCalendarWindows(key string) []CalendarWindow {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return nil
	}
	return parseCalendarWindowsValue(value)
}

func ParseCalendarWindowsValue(value string) ([]CalendarWindow, error) {
	items := parseCalendarWindowsValue(value)
	if len(items) == 0 && strings.TrimSpace(value) != "" {
		return nil, fmt.Errorf("invalid calendar windows")
	}
	return items, nil
}

func parseCalendarWindowsValue(value string) []CalendarWindow {
	segments := strings.Split(value, ";")
	items := make([]CalendarWindow, 0, len(segments))
	for _, segment := range segments {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			continue
		}
		window, ok := parseCalendarWindow(segment)
		if !ok {
			return nil
		}
		items = append(items, window)
	}
	if len(items) == 0 {
		return nil
	}
	return items
}

func parseCalendarWindow(value string) (CalendarWindow, bool) {
	parts := strings.SplitN(strings.TrimSpace(value), "..", 2)
	start, startIsDate, ok := parseCalendarMoment(parts[0])
	if !ok {
		return CalendarWindow{}, false
	}
	if len(parts) == 1 {
		if !startIsDate {
			return CalendarWindow{}, false
		}
		return CalendarWindow{
			Start: start,
			End:   start.Add(24 * time.Hour),
		}, true
	}

	end, endIsDate, ok := parseCalendarMoment(parts[1])
	if !ok {
		return CalendarWindow{}, false
	}
	if endIsDate {
		end = end.Add(24 * time.Hour)
	}
	if !end.After(start) {
		return CalendarWindow{}, false
	}
	return CalendarWindow{
		Start: start,
		End:   end,
	}, true
}

func parseCalendarMoment(value string) (time.Time, bool, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, false, false
	}

	if parsed, err := time.ParseInLocation("2006-01-02", trimmed, time.UTC); err == nil {
		return parsed.UTC(), true, true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05Z07:00"} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.UTC(), false, true
		}
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, trimmed, time.UTC); err == nil {
			return parsed.UTC(), false, true
		}
	}
	return time.Time{}, false, false
}

func parseWeekdays(value string) (map[time.Weekday]struct{}, error) {
	items := map[time.Weekday]struct{}{}
	for _, part := range strings.Split(strings.TrimSpace(strings.ToLower(value)), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		rangeParts := strings.SplitN(part, "-", 2)
		if len(rangeParts) == 1 {
			day, err := parseWeekday(rangeParts[0])
			if err != nil {
				return nil, err
			}
			items[day] = struct{}{}
			continue
		}
		start, err := parseWeekday(rangeParts[0])
		if err != nil {
			return nil, err
		}
		end, err := parseWeekday(rangeParts[1])
		if err != nil {
			return nil, err
		}
		for day := start; ; day = (day + 1) % 7 {
			items[day] = struct{}{}
			if day == end {
				break
			}
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("empty weekdays")
	}
	return items, nil
}

func parseWeekday(value string) (time.Weekday, error) {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "sun":
		return time.Sunday, nil
	case "mon":
		return time.Monday, nil
	case "tue":
		return time.Tuesday, nil
	case "wed":
		return time.Wednesday, nil
	case "thu":
		return time.Thursday, nil
	case "fri":
		return time.Friday, nil
	case "sat":
		return time.Saturday, nil
	default:
		return time.Sunday, fmt.Errorf("invalid weekday")
	}
}

func isValidAlertChannel(value string) bool {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "webhook", "slack", "pagerduty", "email":
		return true
	default:
		return false
	}
}

func parseClock(value string) (int, error) {
	parsed, err := time.Parse("15:04", strings.TrimSpace(value))
	if err != nil {
		return 0, err
	}
	return parsed.Hour()*60 + parsed.Minute(), nil
}
