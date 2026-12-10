ALTER TABLE system_webhook_endpoints
  ADD COLUMN retry_max_attempts INT UNSIGNED NOT NULL DEFAULT 0 AFTER timeout_seconds,
  ADD COLUMN retry_backoff_seconds INT UNSIGNED NOT NULL DEFAULT 5 AFTER retry_max_attempts;
