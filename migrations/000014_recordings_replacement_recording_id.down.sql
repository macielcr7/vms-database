ALTER TABLE recordings
    DROP FOREIGN KEY fk_recordings_replacement_recording_id,
    DROP INDEX idx_recordings_replacement_recording_id,
    DROP COLUMN replacement_recording_id;
