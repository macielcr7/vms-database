DELETE FROM system_config
WHERE `key` IN (
  'alerts.slack.maintenance_calendar_utc',
  'alerts.email.maintenance_calendar_utc'
);
