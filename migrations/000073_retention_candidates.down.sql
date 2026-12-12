ALTER TABLE replay_sessions
    DROP INDEX idx_replay_retention_candidates;

ALTER TABLE recordings
    DROP INDEX idx_recordings_retention_candidates;
