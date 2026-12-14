ALTER TABLE live_stream_sessions
    ADD COLUMN stopped_at TIMESTAMP NULL;

ALTER TABLE recordings
    ADD COLUMN continuation_generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN continuation_start_lease_expires_at DATETIME(6) NULL,
    ADD COLUMN continuation_start_token CHAR(32) CHARACTER SET ascii COLLATE ascii_bin NULL;

ALTER TABLE replay_sessions
    ADD COLUMN capture_generation BIGINT UNSIGNED NOT NULL DEFAULT 0,
    ADD COLUMN capture_start_lease_expires_at DATETIME(6) NULL;
