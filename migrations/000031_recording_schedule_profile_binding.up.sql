ALTER TABLE recording_schedules
  ADD COLUMN profile_id BIGINT UNSIGNED NULL AFTER schedule_name,
  ADD INDEX idx_recording_schedules_profile_id (profile_id);
