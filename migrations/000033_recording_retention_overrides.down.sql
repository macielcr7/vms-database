ALTER TABLE recordings
  DROP INDEX idx_recordings_retention_days,
  DROP COLUMN retention_days;

ALTER TABLE recording_schedules
  DROP INDEX idx_recording_schedules_retention_days,
  DROP COLUMN retention_days;
