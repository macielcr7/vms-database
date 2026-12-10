ALTER TABLE recording_schedules
  DROP INDEX idx_recording_schedules_profile_id,
  DROP COLUMN profile_id;
