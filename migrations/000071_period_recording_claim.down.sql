ALTER TABLE replay_sessions
    DROP COLUMN period_run_unstarted_for_id;

ALTER TABLE period_recordings
    DROP INDEX idx_period_recordings_run_due,
    DROP COLUMN run_lease_expires_at,
    DROP COLUMN run_owner_token;
