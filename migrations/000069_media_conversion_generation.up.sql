ALTER TABLE recordings
    ADD COLUMN conversion_generation BIGINT UNSIGNED NOT NULL DEFAULT 0;

ALTER TABLE replay_sessions
    ADD COLUMN conversion_generation BIGINT UNSIGNED NOT NULL DEFAULT 0;
