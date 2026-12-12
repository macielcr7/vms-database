ALTER TABLE recordings
    ADD COLUMN conversion_lease_expires_at TIMESTAMP(6) NULL,
    ADD COLUMN conversion_reconcile_at TIMESTAMP(6) NULL,
    ADD COLUMN retention_attempt BIGINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN retention_lease_expires_at TIMESTAMP(6) NULL;

ALTER TABLE replay_sessions
    ADD COLUMN conversion_lease_expires_at TIMESTAMP(6) NULL,
    ADD COLUMN conversion_reconcile_at TIMESTAMP(6) NULL,
    ADD COLUMN retention_attempt BIGINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN retention_lease_expires_at TIMESTAMP(6) NULL;

-- Claims created before this migration used a worker clock. Give those claims a
-- full lease from the database clock so clock skew cannot expire a live worker.
UPDATE recordings
SET conversion_lease_expires_at = TIMESTAMPADD(MINUTE, 15, CURRENT_TIMESTAMP(6)),
    updated_at = updated_at
WHERE conversion_status = 'converting';

UPDATE replay_sessions
SET conversion_lease_expires_at = TIMESTAMPADD(MINUTE, 15, CURRENT_TIMESTAMP(6)),
    updated_at = updated_at
WHERE conversion_status = 'converting';
