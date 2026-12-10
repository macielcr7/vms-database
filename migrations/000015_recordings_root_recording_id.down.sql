ALTER TABLE recordings
    DROP INDEX idx_recordings_root_recording_id,
    DROP COLUMN root_recording_id;
