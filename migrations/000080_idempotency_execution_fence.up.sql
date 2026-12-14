ALTER TABLE idempotency_keys ADD COLUMN execution_started_at DATETIME(6) NULL;

-- Earlier gateway replicas may have applied a command before losing its envelope.
UPDATE idempotency_keys
SET execution_started_at = COALESCE(created_at, UTC_TIMESTAMP(6))
WHERE scope LIKE 'gateway:v2:%' AND status IN ('started', 'failed');
