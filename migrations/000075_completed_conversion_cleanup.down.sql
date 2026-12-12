ALTER TABLE replay_sessions
    DROP INDEX idx_replay_completed_cleanup;

ALTER TABLE recordings
    DROP INDEX idx_recordings_completed_cleanup;
