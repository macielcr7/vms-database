ALTER TABLE system_webhook_endpoints
  DROP COLUMN retry_backoff_seconds,
  DROP COLUMN retry_max_attempts;
