ALTER TABLE replay_sessions
    DROP COLUMN capture_start_lease_expires_at,
    DROP COLUMN capture_generation;

ALTER TABLE recordings
    DROP COLUMN continuation_start_token,
    DROP COLUMN continuation_start_lease_expires_at,
    DROP COLUMN continuation_generation;

ALTER TABLE live_stream_sessions
    DROP COLUMN stopped_at;
