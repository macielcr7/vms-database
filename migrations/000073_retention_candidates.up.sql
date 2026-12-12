ALTER TABLE recordings
    ADD INDEX idx_recordings_retention_candidates (retention_attempt, created_at);

ALTER TABLE replay_sessions
    ADD INDEX idx_replay_retention_candidates (retention_attempt, created_at);
