ALTER TABLE period_recordings
    ADD COLUMN run_owner_token VARCHAR(64) NULL,
    ADD COLUMN run_lease_expires_at DATETIME(6) NULL,
    ADD INDEX idx_period_recordings_run_due (status, release_at, run_lease_expires_at, id);

ALTER TABLE replay_sessions
    ADD COLUMN period_run_unstarted_for_id BIGINT UNSIGNED NULL;
