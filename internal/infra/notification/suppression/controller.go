package suppression

import (
	"context"
	"log/slog"
	"strings"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type Config struct {
	Channel        string
	ReNotifyWindow time.Duration
}

type Controller struct {
	repo           portssystem.AlertNotificationStateRepository
	channel        string
	reNotifyWindow time.Duration
}

func New(repo portssystem.AlertNotificationStateRepository, cfg Config) *Controller {
	channel := strings.TrimSpace(cfg.Channel)
	if repo == nil || channel == "" {
		return nil
	}
	return &Controller{
		repo:           repo,
		channel:        channel,
		reNotifyWindow: cfg.ReNotifyWindow,
	}
}

func (c *Controller) ShouldNotify(ctx context.Context, alert domainsystem.Alert) bool {
	if c == nil || c.repo == nil {
		return true
	}

	state, found, err := c.repo.FindNotificationState(ctx, alert.ID, c.channel)
	if err != nil {
		slog.Warn(
			"alert suppression state lookup failed; failing open",
			"event", "DATABASE_ALERT_SUPPRESSION_LOOKUP_FAILED",
			"channel", c.channel,
			"alert_id", alert.ID,
			"alert_type", alert.AlertType,
			"error", err,
		)
		return true
	}
	if !found {
		return true
	}
	if state.LastNotifiedSeverity.IsValid() && alert.Severity.IsValid() && state.LastNotifiedSeverity.LessThan(alert.Severity) {
		return true
	}
	if c.reNotifyWindow <= 0 {
		return true
	}
	return time.Since(state.LastNotifiedAt.UTC()) >= c.reNotifyWindow
}

func (c *Controller) Collapse(alerts []domainsystem.Alert) []domainsystem.Alert {
	if len(alerts) <= 1 {
		return alerts
	}

	indices := make(map[uint64]int, len(alerts))
	collapsed := make([]domainsystem.Alert, 0, len(alerts))
	for _, alert := range alerts {
		if idx, ok := indices[alert.ID]; ok {
			collapsed[idx] = alert
			continue
		}
		indices[alert.ID] = len(collapsed)
		collapsed = append(collapsed, alert)
	}
	return collapsed
}

func (c *Controller) MarkDelivered(ctx context.Context, alerts []domainsystem.Alert) {
	if c == nil || c.repo == nil {
		return
	}

	now := time.Now().UTC()
	for _, alert := range c.Collapse(alerts) {
		params, err := domainsystem.NewAlertNotificationStateUpsertParams(domainsystem.AlertNotificationStateUpsertParams{
			AlertID:    alert.ID,
			Channel:    c.channel,
			Severity:   alert.Severity,
			NotifiedAt: now,
		})
		if err != nil {
			slog.Warn(
				"invalid alert notification state params",
				"event", "DATABASE_ALERT_SUPPRESSION_STATE_INVALID",
				"channel", c.channel,
				"alert_id", alert.ID,
				"error", err,
			)
			continue
		}
		if _, err := c.repo.UpsertNotificationState(ctx, params); err != nil {
			slog.Warn(
				"failed to persist alert notification state",
				"event", "DATABASE_ALERT_SUPPRESSION_STATE_WRITE_FAILED",
				"channel", c.channel,
				"alert_id", alert.ID,
				"alert_type", alert.AlertType,
				"error", err,
			)
		}
	}
}
