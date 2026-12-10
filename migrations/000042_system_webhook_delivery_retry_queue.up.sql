ALTER TABLE system_webhook_deliveries
  ADD COLUMN retry_of_delivery_id BIGINT UNSIGNED NULL AFTER error_message,
  ADD COLUMN attempt_number INT UNSIGNED NOT NULL DEFAULT 1 AFTER retry_of_delivery_id,
  ADD COLUMN max_attempts INT UNSIGNED NOT NULL DEFAULT 1 AFTER attempt_number,
  ADD COLUMN retry_backoff_seconds INT UNSIGNED NOT NULL DEFAULT 0 AFTER max_attempts,
  ADD COLUMN next_attempt_at DATETIME NULL AFTER retry_backoff_seconds,
  ADD COLUMN retry_claimed_at DATETIME NULL AFTER next_attempt_at,
  ADD COLUMN payload_json JSON NULL AFTER retry_claimed_at,
  ADD KEY idx_system_webhook_deliveries_next_attempt_at (next_attempt_at, retry_claimed_at),
  ADD KEY idx_system_webhook_deliveries_retry_of_delivery_id (retry_of_delivery_id);
