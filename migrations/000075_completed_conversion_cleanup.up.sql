ALTER TABLE recordings
    ADD INDEX idx_recordings_completed_cleanup (conversion_status, original_deleted, id);

ALTER TABLE replay_sessions
    ADD INDEX idx_replay_completed_cleanup (conversion_status, original_deleted, id);
