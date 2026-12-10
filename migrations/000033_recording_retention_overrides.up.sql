ALTER TABLE recording_schedules
  ADD COLUMN retention_days INT UNSIGNED NULL AFTER profile_id,
  ADD INDEX idx_recording_schedules_retention_days (retention_days);

ALTER TABLE recordings
  ADD COLUMN retention_days INT UNSIGNED NULL AFTER schedule_id,
  ADD INDEX idx_recordings_retention_days (retention_days);
