ALTER TABLE recordings
    ADD COLUMN source_frame_rate VARCHAR(64) NOT NULL DEFAULT '';

ALTER TABLE replay_sessions
    ADD COLUMN source_frame_rate VARCHAR(64) NOT NULL DEFAULT '';
