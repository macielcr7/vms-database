ALTER TABLE replay_sessions
    DROP COLUMN retention_lease_expires_at,
    DROP COLUMN retention_attempt,
    DROP COLUMN conversion_reconcile_at,
    DROP COLUMN conversion_lease_expires_at;

ALTER TABLE recordings
    DROP COLUMN retention_lease_expires_at,
    DROP COLUMN retention_attempt,
    DROP COLUMN conversion_reconcile_at,
    DROP COLUMN conversion_lease_expires_at;
