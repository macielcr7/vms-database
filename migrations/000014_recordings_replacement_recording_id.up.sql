ALTER TABLE recordings
    ADD COLUMN replacement_recording_id BIGINT UNSIGNED NULL AFTER status_message,
    ADD CONSTRAINT fk_recordings_replacement_recording_id
        FOREIGN KEY (replacement_recording_id) REFERENCES recordings(id) ON DELETE SET NULL,
    ADD INDEX idx_recordings_replacement_recording_id (replacement_recording_id);
